package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// binaryStem 是发布产物里主程序的名字，与 .goreleaser.yaml 的 binary 一致。
const binaryStem = "lumo"

const binaryPerm os.FileMode = 0o755
const backupPerm os.FileMode = 0o700
const selfCheckTimeout = 20 * time.Second

func exeExt() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func binaryName() string { return binaryStem + exeExt() }

// Installer 把下载好的发布包替换到当前主程序与外部前端目录（不覆盖 themes 与 plugins）。
type Installer struct {
	env       Environment
	backupDir string
	webDir    string
}

// NewInstaller 构造安装器。webDir 非空时同步更新前端静态资源目录。
func NewInstaller(env Environment, backupDir string, webDir ...string) *Installer {
	var targetWeb string
	if len(webDir) > 0 {
		targetWeb = webDir[0]
	}
	return &Installer{env: env, backupDir: backupDir, webDir: targetWeb}
}

// Install 安装一个已经过校验和核对的发布包，返回备份文件名。
func (i *Installer) Install(ctx context.Context, archivePath string, expect Version, currentVersion string) (string, error) {
	staged, err := i.stage(archivePath)
	if err != nil {
		return "", err
	}
	binCommitted := false
	defer func() {
		if !binCommitted {
			_ = os.Remove(staged)
		}
	}()

	if checkErr := selfCheck(ctx, staged, expect); checkErr != nil {
		return "", checkErr
	}

	var stagedWeb string
	webCommitted := false
	if i.webDir != "" {
		stagedWeb, err = i.stageWeb(archivePath)
		if err != nil {
			return "", err
		}
		defer func() {
			if !webCommitted {
				_ = os.RemoveAll(stagedWeb)
			}
		}()
	}

	backup, err := i.backup(currentVersion)
	if err != nil {
		return "", err
	}

	if replaceErr := replaceExecutable(staged, i.env.Executable); replaceErr != nil {
		_ = os.Remove(filepath.Join(i.backupDir, backup))
		return "", replaceErr
	}
	binCommitted = true

	if stagedWeb != "" {
		if webErr := replaceWebDir(stagedWeb, i.webDir); webErr != nil {
			// 前端目录替换失败时尽量用刚生成的备份回滚主程序，避免前后端版本错位
			_ = rollbackExecutable(filepath.Join(i.backupDir, backup), i.env.Executable)
			return "", webErr
		}
		webCommitted = true
	}

	return backup, nil
}

func (i *Installer) stage(archivePath string) (string, error) {
	f, err := os.CreateTemp(i.env.Dir, ".lumo-new-*"+exeExt())
	if err != nil {
		return "", fmt.Errorf("在程序目录创建临时文件: %w", err)
	}
	staged := f.Name()
	_ = f.Close()

	if err := extractBinary(archivePath, staged); err != nil {
		_ = os.Remove(staged)
		return "", err
	}
	return staged, nil
}

func (i *Installer) stageWeb(archivePath string) (string, error) {
	absWeb, err := filepath.Abs(i.webDir)
	if err != nil {
		return "", fmt.Errorf("解析前端目录路径: %w", err)
	}
	parent := filepath.Dir(absWeb)
	if mkErr := os.MkdirAll(parent, 0o755); mkErr != nil {
		return "", fmt.Errorf("创建前端父目录: %w", mkErr)
	}
	staging, err := os.MkdirTemp(parent, ".lumo-web-new-*")
	if err != nil {
		return "", fmt.Errorf("创建前端暂存目录: %w", err)
	}
	if extractErr := extractWebAssets(archivePath, staging); extractErr != nil {
		_ = os.RemoveAll(staging)
		return "", extractErr
	}
	return staging, nil
}

func replaceWebDir(staged, dst string) error {
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("解析前端目录路径: %w", err)
	}
	oldDir := absDst + ".old"
	_ = os.RemoveAll(oldDir)

	hadOld := false
	if _, statErr := os.Stat(absDst); statErr == nil {
		if renameErr := os.Rename(absDst, oldDir); renameErr != nil {
			return fmt.Errorf("备份旧前端目录: %w", renameErr)
		}
		hadOld = true
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("检查前端目录: %w", statErr)
	}

	if renameErr := os.Rename(staged, absDst); renameErr != nil {
		if hadOld {
			_ = os.Rename(oldDir, absDst)
		}
		return fmt.Errorf("替换前端目录: %w", renameErr)
	}
	if hadOld {
		_ = os.RemoveAll(oldDir)
	}
	return nil
}

func rollbackExecutable(backupPath, targetExe string) error {
	tmp := targetExe + ".rollback"
	src, err := os.Open(backupPath)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, binaryPerm)
	if err != nil {
		return err
	}
	if _, copyErr := io.Copy(dst, src); copyErr != nil {
		_ = dst.Close()
		_ = os.Remove(tmp)
		return copyErr
	}
	_ = dst.Close()
	if replaceErr := replaceExecutable(tmp, targetExe); replaceErr != nil {
		_ = os.Remove(tmp)
		return replaceErr
	}
	return nil
}

func (i *Installer) backup(currentVersion string) (string, error) {
	if err := os.MkdirAll(i.backupDir, 0o750); err != nil {
		return "", fmt.Errorf("创建备份目录: %w", err)
	}

	name := backupName(currentVersion, time.Now())
	dst := filepath.Join(i.backupDir, name)

	src, err := os.Open(i.env.Executable)
	if err != nil {
		return "", fmt.Errorf("读取当前程序: %w", err)
	}
	defer func() { _ = src.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, backupPerm)
	if err != nil {
		return "", fmt.Errorf("创建备份文件: %w", err)
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return "", fmt.Errorf("写入备份文件: %w", err)
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return "", fmt.Errorf("写入备份文件: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return "", fmt.Errorf("写入备份文件: %w", err)
	}
	return name, nil
}

func selfCheck(ctx context.Context, path string, expect Version) error {
	ctx, cancel := context.WithTimeout(ctx, selfCheckTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, path, "version", "-json").Output()
	if err != nil {
		return fmt.Errorf("新版本自检失败，它在本机无法运行：%w", err)
	}

	var info struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return fmt.Errorf("新版本自检失败，输出不是预期的版本信息：%w", err)
	}
	got, ok := ParseVersion(info.Version)
	if !ok {
		return fmt.Errorf("新版本自检失败，版本号无法解析：%q", info.Version)
	}
	if expect.Raw != "" && CompareVersions(got, expect) != 0 {
		return fmt.Errorf("新版本自检失败，包里装的是 %s 而不是 %s", got.Raw, expect.Raw)
	}
	return nil
}
