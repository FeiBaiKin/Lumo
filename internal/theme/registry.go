package theme

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// DefaultThemeName 是默认优先选用的主题标识（若已安装在 themes 目录下）。
const DefaultThemeName = "ink"

// Loaded 是一个已加载并可用的主题。
type Loaded struct {
	// Manifest 是主题元信息。
	Manifest Manifest
	// Dir 是主题目录的绝对路径。
	Dir string
	// FS 是主题包的根文件系统。
	FS fs.FS
	// Static 是 static 子目录的文件系统；主题没有 static 时为 nil。
	Static fs.FS
	// AssetVersion 是静态资源的内容指纹，模板把它挂在资源 URL 的查询串上。
	AssetVersion string
	// Templates 是模板名列表（主题自己提供的）。
	Templates []string

	engine   *reloadable
	settings *compiledSettings
}

// Engine 返回当前的模板引擎。
func (l *Loaded) Engine() *Engine { return l.engine.get() }

// SettingGroups 返回主题声明的设置分组。
func (l *Loaded) SettingGroups() []*compiledGroup { return l.settings.groups }

// Registry 持有全部已加载主题与当前启用项。
type Registry struct {
	root   string
	logger *slog.Logger

	mu      sync.RWMutex
	themes  map[string]*Loaded
	active  string
	broken  map[string]string
	devMode bool
}

// RegistryOptions 是构造 Registry 的参数。
type RegistryOptions struct {
	// Root 是主题安装目录（默认 ./themes）。
	Root string
	// Logger 记录加载与重载事件。
	Logger *slog.Logger
	// DevMode 为真时轮询模板改动并自动重解析。
	DevMode bool
}

// NewRegistry 构造空主题注册表；实际主题由 LoadInstalled 或 Load 从磁盘加载。
func NewRegistry(opts *RegistryOptions) *Registry {
	return &Registry{
		root:    opts.Root,
		logger:  opts.Logger,
		themes:  map[string]*Loaded{},
		broken:  map[string]string{},
		devMode: opts.DevMode,
	}
}

// LoadInstalled 扫描并加载 root 下已安装的主题。
func (r *Registry) LoadInstalled() error {
	names, err := ListInstalled(r.root)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := r.Load(name); err != nil {
			r.recordBroken(name, err.Error())
			if r.logger != nil {
				r.logger.Warn("主题加载失败", slog.String("theme", name), slog.Any("error", err))
			}
		}
	}
	return nil
}

// Load 加载（或重新加载）一个已安装主题。
func (r *Registry) Load(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%w：非法主题名 %q", ErrInvalidPackage, name)
	}
	dir := filepath.Join(r.root, name)
	absDir, absErr := filepath.Abs(dir)
	if absErr == nil {
		dir = absDir
	}
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ErrNotFound
		}
		return fmt.Errorf("检查主题目录: %w", err)
	}

	loaded, err := loadFS(name, os.DirFS(dir), dir)
	if err != nil {
		return err
	}
	if loaded.Manifest.Name != name {
		return fmt.Errorf("%w：%s 声明的 name 为 %q，与目录名不一致",
			ErrInvalidPackage, name, loaded.Manifest.Name)
	}

	r.mu.Lock()
	r.themes[name] = loaded
	delete(r.broken, name)
	r.refreshFallbacksLocked()
	r.mu.Unlock()
	return nil
}

// refreshFallbacksLocked 更新各主题的模板回退目标：若 ink 已安装则以其为可选模板回退，否则清空回退。
func (r *Registry) refreshFallbacksLocked() {
	var fb *Engine
	if def, ok := r.themes[DefaultThemeName]; ok {
		fb = def.Engine()
	}
	for _, l := range r.themes {
		if fb != nil && l.Manifest.Name != DefaultThemeName {
			l.Engine().SetFallback(fb)
		} else {
			l.Engine().SetFallback(nil)
		}
	}
}

func loadFS(name string, fsys fs.FS, dir string) (*Loaded, error) {
	manifest, err := readManifestFS(fsys)
	if err != nil {
		return nil, err
	}
	templatesFS, err := fs.Sub(fsys, DirTemplates)
	if err != nil {
		return nil, fmt.Errorf("%w：缺少 %s 目录", ErrInvalidPackage, DirTemplates)
	}
	names, err := collectTemplateNames(templatesFS)
	if err != nil {
		return nil, err
	}
	if tmplErr := validateTemplates(names); tmplErr != nil {
		return nil, tmplErr
	}

	build := func() (*Engine, error) {
		return parseEngine(name, templatesFS, baseFuncs())
	}
	engine, err := build()
	if err != nil {
		return nil, err
	}

	decl, err := readSettingsFS(fsys)
	if err != nil {
		return nil, err
	}
	compiled, err := compileSettings(manifest.Name, decl)
	if err != nil {
		return nil, err
	}

	loaded := &Loaded{
		Manifest:  *manifest,
		Dir:       dir,
		FS:        fsys,
		Templates: names,
		engine:    &reloadable{current: engine, build: build},
		settings:  compiled,
	}
	if staticFS, err := fs.Sub(fsys, DirStatic); err == nil {
		if _, statErr := fs.Stat(staticFS, "."); statErr == nil {
			loaded.Static = staticFS
			loaded.AssetVersion = assetVersion(staticFS)
		}
	}
	return loaded, nil
}

func assetVersion(staticFS fs.FS) string {
	hash := fnv.New32a()
	_ = fs.WalkDir(staticFS, ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, statErr := entry.Info()
		if statErr != nil {
			return statErr
		}
		fmt.Fprintf(hash, "%s|%d|%d\n", p, info.Size(), info.ModTime().UnixNano())
		return nil
	})
	return strconv.FormatUint(uint64(hash.Sum32()), 36)
}

// Active 返回当前启用的主题；尚未安装任何主题时返回 nil。
func (r *Registry) Active() *Loaded {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if loaded, ok := r.themes[r.active]; ok {
		return loaded
	}
	if def, ok := r.themes[DefaultThemeName]; ok {
		return def
	}
	for _, loaded := range r.themes {
		return loaded
	}
	return nil
}

// ActiveName 返回当前启用的主题名。
func (r *Registry) ActiveName() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.active
}

// EnsureActive 在未指定或原启用主题缺失时选定一个可用主题（优先 ink，其次按名称取第一个）。
func (r *Registry) EnsureActive() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active != "" {
		if _, ok := r.themes[r.active]; ok {
			return r.active
		}
	}
	if _, ok := r.themes[DefaultThemeName]; ok {
		r.active = DefaultThemeName
		return r.active
	}
	names := make([]string, 0, len(r.themes))
	for name := range r.themes {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > 0 {
		r.active = names[0]
	} else {
		r.active = ""
	}
	return r.active
}

// Get 按名称取已加载主题。
func (r *Registry) Get(name string) (*Loaded, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	loaded, ok := r.themes[name]
	return loaded, ok
}

// Activate 切换启用主题。调用方负责持久化。
func (r *Registry) Activate(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.themes[name]; !ok {
		return ErrNotFound
	}
	r.active = name
	return nil
}

// Unload 从注册表移除一个主题（不删磁盘文件）。
func (r *Registry) Unload(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.themes, name)
	delete(r.broken, name)
	if r.active == name {
		r.active = ""
		if _, ok := r.themes[DefaultThemeName]; ok {
			r.active = DefaultThemeName
		} else {
			names := make([]string, 0, len(r.themes))
			for k := range r.themes {
				names = append(names, k)
			}
			sort.Strings(names)
			if len(names) > 0 {
				r.active = names[0]
			}
		}
	}
	r.refreshFallbacksLocked()
}

// List 返回全部已加载主题，按名称排序。
func (r *Registry) List() []*Loaded {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Loaded, 0, len(r.themes))
	for _, loaded := range r.themes {
		out = append(out, loaded)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Manifest.Name < out[j].Manifest.Name
	})
	return out
}

// Broken 返回加载失败的主题及其原因。
func (r *Registry) Broken() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]string, len(r.broken))
	for k, v := range r.broken {
		out[k] = v
	}
	return out
}

func (r *Registry) recordBroken(name, reason string) {
	r.mu.Lock()
	r.broken[name] = reason
	r.mu.Unlock()
}

// DevMode 报告是否处于开发模式。
func (r *Registry) DevMode() bool { return r.devMode }

// Reload 重新解析指定主题的模板，供开发模式与后台手动触发使用。
func (r *Registry) Reload(name string) error {
	loaded, ok := r.Get(name)
	if !ok {
		return ErrNotFound
	}
	if loaded.Dir == "" {
		return nil
	}
	if err := loaded.engine.reload(); err != nil {
		return err
	}
	r.mu.Lock()
	r.refreshFallbacksLocked()
	r.mu.Unlock()
	if r.logger != nil {
		r.logger.Debug("主题模板已重载", slog.String("theme", name))
	}
	return nil
}

const watchInterval = time.Second

// Watch 在开发模式下轮询当前启用主题的目录，检测到改动即重解析模板。
func (r *Registry) Watch(ctx context.Context) {
	if !r.devMode {
		return
	}
	if r.logger != nil {
		r.logger.Info("主题开发模式已启用，模板改动将自动重载",
			slog.Duration("interval", watchInterval))
	}

	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()
	fingerprints := map[string]string{}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			loaded := r.Active()
			if loaded == nil || loaded.Dir == "" {
				continue
			}
			current, err := fingerprint(filepath.Join(loaded.Dir, DirTemplates))
			if err != nil {
				continue
			}

			name := loaded.Manifest.Name
			previous, seen := fingerprints[name]
			fingerprints[name] = current
			switch {
			case !seen:
				continue
			case previous == current:
				continue
			}

			if err := r.Reload(name); err != nil {
				if r.logger != nil {
					r.logger.Warn("主题模板重载失败，仍使用上一版",
						slog.String("theme", name), slog.Any("error", err))
				}
				continue
			}
			if r.logger != nil {
				r.logger.Info("主题模板已重载", slog.String("theme", name))
			}
		}
	}
}

func fingerprint(dir string) (string, error) {
	var sb []byte
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return statErr
		}
		sb = append(sb, p...)
		sb = append(sb, byte('|'))
		sb = append(sb, []byte(info.ModTime().UTC().Format(time.RFC3339Nano))...)
		sb = append(sb, byte('|'))
		sb = append(sb, []byte(itoa(int(info.Size())))...)
		sb = append(sb, byte('\n'))
		return nil
	})
	if err != nil {
		return "", err
	}
	return string(sb), nil
}
