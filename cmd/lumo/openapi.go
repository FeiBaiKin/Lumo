package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/FeiBaiKin/lumo/internal/app"
	"github.com/FeiBaiKin/lumo/internal/config"
	"github.com/FeiBaiKin/lumo/internal/database"
	"github.com/FeiBaiKin/lumo/internal/install"
	"github.com/FeiBaiKin/lumo/internal/logging"
	"github.com/FeiBaiKin/lumo/internal/server"
	"github.com/FeiBaiKin/lumo/internal/version"
)

// runOpenAPI 导出 OpenAPI 规范，供前端生成 TypeScript 客户端。
//
// 走与 serve 完全相同的注册路径（registerAPI）；装配阶段不访问数据库，
// 用占位句柄让各模块完整挂载全部接口。
func runOpenAPI(args []string) error {
	fs := flag.NewFlagSet("openapi", flag.ContinueOnError)
	configPath := fs.String("config", "", "配置文件路径，默认按序尝试 ./config.yaml、./config.yml")
	out := fs.String("o", "", "输出文件路径；留空写到标准输出")
	legacy := fs.Bool("3.0", false, "导出 OpenAPI 3.0 降级版本，默认 3.1")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	logger := logging.New(io.Discard, logging.Options{Level: cfg.Log.Level, Format: cfg.Log.Format})
	db := database.NewStub()

	core := newCoreStack(db, cfg.Server.SecureCookies, logger)
	_, planes := server.NewRouter(&server.Options{
		Logger:        logger,
		Authenticator: core.Authenticator,
		Version:       version.Get().Version,
		MaxBodySize:   cfg.Server.MaxBodySize,
		MaxUploadSize: cfg.Server.MaxUploadSize,
		WebDir:        cfg.WebDir,
	})
	application := app.New(&app.Options{Config: cfg, DB: db, Logger: logger, Router: planes})
	// 安装向导的端点也要进规范：Console 的 TS 类型从它生成，缺了就只能手写。
	installer := install.New(install.Options{
		Config:  cfg,
		DataDir: cfg.DataDir,
		Logger:  logger,
		Version: version.Get().Version,
	})
	if regErr := registerAPI(core, planes, application, installer, logger); regErr != nil {
		return regErr
	}

	spec := planes.OpenAPI()
	var raw []byte
	if *legacy {
		raw, err = spec.Downgrade()
	} else {
		raw, err = spec.MarshalJSON()
	}
	if err != nil {
		return fmt.Errorf("序列化 OpenAPI 规范: %w", err)
	}

	// 缩进后再写：生成物要进版本库，逐行 diff 才看得出接口改了什么。
	var pretty bytes.Buffer
	if indentErr := json.Indent(&pretty, raw, "", "  "); indentErr != nil {
		return fmt.Errorf("格式化 OpenAPI 规范: %w", indentErr)
	}
	pretty.WriteByte('\n')

	if *out == "" {
		_, err = os.Stdout.Write(pretty.Bytes())
		return err
	}
	if dirErr := os.MkdirAll(filepath.Dir(*out), 0o755); dirErr != nil {
		return fmt.Errorf("创建输出目录: %w", dirErr)
	}
	if writeErr := os.WriteFile(*out, pretty.Bytes(), 0o600); writeErr != nil {
		return fmt.Errorf("写入 %s: %w", *out, writeErr)
	}
	// 进度写标准错误，标准输出留给规范本身。
	fmt.Fprintf(os.Stderr, "已写出 %s（%d 条路径）\n", *out, len(spec.Paths))
	return nil
}
