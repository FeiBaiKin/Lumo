package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/FeiBaiKin/lumo/internal/account"
	"github.com/FeiBaiKin/lumo/internal/api"
	"github.com/FeiBaiKin/lumo/internal/app"
	"github.com/FeiBaiKin/lumo/internal/config"
	"github.com/FeiBaiKin/lumo/internal/console"
	"github.com/FeiBaiKin/lumo/internal/database"
	"github.com/FeiBaiKin/lumo/internal/httpx"
	"github.com/FeiBaiKin/lumo/internal/install"
	"github.com/FeiBaiKin/lumo/internal/logging"
	"github.com/FeiBaiKin/lumo/internal/media"
	"github.com/FeiBaiKin/lumo/internal/plugin"
	"github.com/FeiBaiKin/lumo/internal/server"
	"github.com/FeiBaiKin/lumo/internal/theme"
	"github.com/FeiBaiKin/lumo/internal/update"
	"github.com/FeiBaiKin/lumo/internal/version"
	"github.com/FeiBaiKin/lumo/internal/workdir"
)

// runServe 启动 HTTP 服务。
//
// 生命周期：配置 → 数据库 → 路由与认证栈 → 模块装配 → 迁移 → 播种与模块启动 → 对外服务。
// 迁移必须在模块启动之前：Start 是模块第一次被允许访问数据库的时机。
//
// 没有数据库连接信息时先走安装向导（见 install.go），装完带着写好的配置回到这里
// 重来一轮 —— 站长不必再手动重启进程。
func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	configPath := fs.String("config", "", "配置文件路径，默认按序尝试 ./config.yaml、./config.yml")
	addr := fs.String("addr", "", "监听地址，覆盖配置与环境变量")
	noMigrate := fs.Bool("no-migrate", false, "跳过启动时自动迁移")
	debugSQL := fs.Bool("debug-sql", false, "打印 SQL 语句（仅开发用）")
	if err := fs.Parse(args); err != nil {
		return err
	}

	for {
		cfg, err := config.Load(*configPath)
		if err != nil {
			return err
		}
		// 命令行参数优先级最高，覆盖配置文件与环境变量。
		if *addr != "" {
			cfg.Server.Addr = *addr
		}
		if *noMigrate {
			cfg.Database.AutoMigrate = false
		}

		logger, closeLog := newLogger(cfg)

		if cfg.Database.DSN == "" {
			installed, installErr := runInstallServe(cfg, logger)
			closeLog()
			if installErr != nil {
				return installErr
			}
			if !installed {
				return nil
			}
			continue
		}
		relaunch, siteErr := runSite(cfg, logger, *debugSQL)
		closeLog()
		if siteErr != nil {
			return siteErr
		}
		// 在线升级换掉了程序文件：进程已经停机、模块与数据库都关好了，
		// 现在才轮到把新版本拉起来（见 internal/update）。
		if relaunch != nil {
			return relaunch()
		}
		return nil
	}
}

// newLogger 构造日志器，并返回退出前要调用的关闭函数。
//
// 控制台那一路始终在：Docker 用户看 docker logs、systemd 用户看 journalctl，
// 断掉它等于断掉这两种部署方式的排障入口。文件那一路是后台日志页的数据来源，
// 由 log.file 控制，默认开。
//
// 日志文件打不开（目录只读、磁盘满）不让启动失败：能对外服务比能记日志更要紧，
// 退回只写控制台并把原因说清楚。
func newLogger(cfg config.Config) (logger *slog.Logger, closeLog func()) {
	opts := logging.Options{Level: cfg.Log.Level, Format: cfg.Log.Format}
	if !cfg.Log.File {
		return logging.New(os.Stdout, opts), func() {}
	}

	dir := filepath.Join(cfg.DataDir, workdir.LogsDirName)
	rotator, err := logging.NewRotatingFile(logging.RotateOptions{
		Dir:        dir,
		RetainDays: cfg.Log.RetainDays,
		MaxSizeMB:  cfg.Log.MaxSizeMB,
	})
	if err != nil {
		logger := logging.New(os.Stdout, opts)
		logger.Warn("日志文件不可用，本次只输出到控制台（后台日志页会是空的）",
			slog.String("dir", dir), slog.Any("error", err))
		return logger, func() {}
	}
	return logging.NewTee(os.Stdout, rotator, opts), func() { _ = rotator.Close() }
}

// runSite 是配置齐备时的正常启动路径。
//
// 返回的函数非 nil 时表示在线升级已经把新版本装好，调用它即以新版本重启；
// 这件事必须等到本函数返回、defer 里的模块与数据库都关闭之后才做。
func runSite(cfg config.Config, logger *slog.Logger, debugSQL bool) (func() error, error) {
	info := version.Get()
	webBuilt := console.Built(cfg.WebDir)
	logger.Info("启动 Lumo",
		slog.String("version", info.Version),
		slog.String("commit", info.Commit),
		slog.String("addr", cfg.Server.Addr),
		slog.String("webDir", cfg.WebDir),
		slog.Bool("webBuilt", webBuilt),
	)
	if !webBuilt {
		logger.Warn("Console 前端产物不存在，后台界面不可用；请执行 task web:build 构建前端",
			slog.String("webDir", cfg.WebDir))
	}

	dataDir, err := workdir.Init(cfg.DataDir, logger)
	if err != nil {
		return nil, err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// 在装好新版本之后，升级模块要能自己发起一次停机，而 signal 那一层只认信号。
	// 故在它之上再套一层可主动取消的 context，下面一切仍用同一个 ctx。
	ctx, requestShutdown := context.WithCancel(ctx)
	defer requestShutdown()

	// 数据库是核心依赖：DSN 缺失或连接失败都应让启动失败，
	// 而不是带着半残状态对外服务。
	if dsnErr := cfg.RequireDSN(); dsnErr != nil {
		return nil, dsnErr
	}
	db, err := database.Open(ctx, cfg.Database, debugSQL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	logger.Info("数据库已连接", slog.String("dsn", cfg.RedactedDSN()))
	db.LogInfo(ctx, logger)

	s, err := assembleSite(ctx, cfg, db, dataDir, info, logger)
	if err != nil {
		return nil, err
	}
	root, application, core := s.root, s.application, s.core

	// 升级模块拿到「请求停机」的入口：它装完新版本后调它，停机走完由
	// runServe 接着把新版本拉起来。
	if updates := update.From(application); updates != nil {
		updates.Service().OnShutdownRequest(requestShutdown)
	}

	// 停机顺序：srv.Run 收到信号后先停止接收新请求并排空 HTTP（最多
	// ShutdownTimeout），返回后才执行本 defer 的模块关闭；邮件队列等模块
	// 到这里才停止入队并做限时排空。deploy/docker-compose.yml 的
	// stop_grace_period 按「HTTP 排空 + 模块清理」的总预算取值。
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()
		if err := application.Close(closeCtx); err != nil {
			logger.Error("关闭模块失败", slog.Any("error", err))
		}
	}()

	// 后台定期清理过期会话与限流计数。
	go core.Service.StartCleanup(ctx, db.DB, time.Hour)

	registerHealth(root, db, &info, readinessProbeTimeout)
	logger.Info("API 规范与文档已就绪",
		slog.String("openapi", api.OpenAPIPath+".json"),
		slog.String("docs", api.DocsPath))

	srv := server.New(root, &cfg.Server, logger)
	if err := srv.Run(ctx); err != nil {
		return nil, err
	}
	logger.Info("已退出")

	if updates := update.From(application); updates != nil && updates.Service().RelaunchPending() {
		return updates.Service().Relaunch, nil
	}
	return nil, nil
}

// assembledSite 是装配完毕、可以对外服务的整站。
type assembledSite struct {
	root        chi.Router
	application *app.App
	core        *coreStack
}

// assembleSite 装配整站：认证栈、三平面与全部模块，跑迁移与播种，启动模块，最后挂上访客前台。
//
// serve 与集成测试共用这一条路径，测试验证的因此就是线上跑的那一套装配。
// db 与 ctx 归调用方：ctx 取消时模块的后台任务退出，模块关闭由调用方经 application.Close 完成。
func assembleSite(ctx context.Context, cfg config.Config, db *database.DB, dataDir string,
	info version.Info, logger *slog.Logger) (*assembledSite, error) {
	// 认证栈。构造不触库，可以在迁移之前完成。
	core := newCoreStack(db, cfg.Server.SecureCookies, logger)

	if !cfg.Server.SecureCookies {
		logger.Warn("会话 Cookie 未启用 Secure，仅适用于本地 HTTP 开发；生产环境请设 LUMO_SECURE_COOKIES=true")
	}

	clientIP, err := httpx.NewClientIPResolver(cfg.Server.TrustedProxies)
	if err != nil {
		return nil, err
	}
	if len(cfg.Server.TrustedProxies) == 0 {
		logger.Info("未配置可信代理，将忽略 X-Forwarded-For 并使用直连地址")
	}

	root, planes := server.NewRouter(&server.Options{
		Logger:        logger,
		Authenticator: core.Authenticator,
		ClientIP:      clientIP,
		Version:       info.Version,
		MaxBodySize:   cfg.Server.MaxBodySize,
		MaxUploadSize: cfg.Server.MaxUploadSize,
		// 本地存储的附件由核心以静态文件提供；换成 S3 后这个目录只是空着，无害。
		UploadsDir: filepath.Join(dataDir, media.UploadsDirName),
		WebDir:     cfg.WebDir,
	})

	// 功能模块装配。此时只注册能力与接口，不访问数据库。
	// 必须先于下面的处理器构造：权限清单由模块声明，处理器要在请求时读得到。
	application := app.New(&app.Options{
		Config: cfg,
		DB:     db,
		Logger: logger,
		Router: planes,
	})
	// 正常模式下安装向导已经关闭，但仍要注册那组端点：一是规范里得有它们
	// （Console 的类型从规范生成），二是给「已安装」一个明确的 409 而不是 404。
	installer := install.New(install.Options{
		Config:  cfg,
		DataDir: dataDir,
		Logger:  logger,
		Version: info.Version,
	})

	// 核心端点与全部功能模块，与 openapi 命令共用同一条注册路径（见 core.go）。
	if regErr := registerAPI(core, planes, application, installer, logger); regErr != nil {
		return nil, regErr
	}

	if cfg.Database.AutoMigrate {
		if upErr := runMigrations(ctx, db, migrationSources(application), cfg.Database, logger); upErr != nil {
			return nil, upErr
		}
	} else {
		logger.Warn("已跳过自动迁移，schema 可能落后于当前版本")
	}

	// 内置角色每次启动都以代码为准同步，确保升级后新增权限生效。
	if seedErr := core.Users.SeedRoles(ctx); seedErr != nil {
		return nil, seedErr
	}
	if count, cErr := core.Users.CountUsers(ctx); cErr == nil && count == 0 {
		logger.Warn("尚无任何用户，请执行 lumo admin create-user 创建初始管理员")
	}

	// 迁移完成，模块可以开始播种数据、启动后台任务。
	if startErr := application.Start(ctx); startErr != nil {
		return nil, startErr
	}

	// 插件的接口与静态文件：路径由插件在运行时声明，不进接口规范，挂在根路由上。
	if plugins := plugin.From(application); plugins != nil {
		plugins.MountRoutes(root, core.Authenticator.Optional)
	}

	// 访客前台必须最后挂载：它的兜底路由 /{slug}（独立页面）与 NotFound
	// 会吞掉根路径下的一切单段路径，排在 /console/、/uploads/ 与 SEO 文档之前
	// 就会把它们全部遮蔽。
	//
	// 前台不经三平面，故登录态要靠 auth 的 Optional 中间件注入；
	// account 必须先于 theme 挂载，否则它的固定路径（/login 等）会被
	// theme 的 /{slug} 当成独立页面吞掉。
	accounts := account.From(application)
	themes := theme.From(application)
	// 页眉账户菜单里的退出登录是一张表单，令牌由 account 的双提交签发。
	// 在这里接线而不是让 theme 去引 account：account 依赖 theme 渲染页面，
	// 反向引用就是一个导入环，而装配点本来就是解这种环的地方。
	if accounts != nil && themes != nil {
		themes.Renderer().UseFormCSRF(accounts.EnsureFormCSRF)
	}
	if accounts != nil {
		accounts.MountFrontend(root, core.Authenticator.Optional)
	}
	if themes != nil {
		themes.MountFrontend(root, core.Authenticator.Optional)
		logger.Info("访客前台已挂载", slog.String("theme", themes.Registry().ActiveName()))
	}

	return &assembledSite{root: root, application: application, core: core}, nil
}

// readinessProbeTimeout 是 /readyz 数据库探测的独立期限（审查建议 2–3 秒，取中值）。
//
// 不能只依赖请求 context 或 HTTP WriteTimeout：数据库黑洞或连接池耗尽时
// PingContext 会一直等待，探针永远不返回 503，负载均衡无法摘流，
// 停机排空也会被拖长。超时按数据库不可用处理（503）。
const readinessProbeTimeout = 3 * time.Second

// pinger 是健康探测所需的数据库能力。抽象成接口便于测试注入阻塞探针，
// 验证超时路径；生产装配传 *database.DB。
type pinger interface {
	PingContext(ctx context.Context) error
}

// registerHealth 挂载健康检查端点。
//
// /healthz 只报进程存活，不触库；/readyz 额外探测数据库，用于负载均衡摘流判断。
// 它们是运维探针而非业务接口，故不进 OpenAPI 文档。
// 两者免认证，只带版本号；提交号与构建时间走需登录的 /api/v1/console/build。
// readyTimeout 独立于请求 context，测试可传短期限验证超时行为。
func registerHealth(root chi.Router, db pinger, info *version.Info, readyTimeout time.Duration) {
	root.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, r, http.StatusOK, map[string]any{
			keyStatus:  "ok",
			keyVersion: info.Version,
		})
	})

	root.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		// 在请求 context 之上再叠一层独立期限：请求取消能提前结束探测，
		// 但探测本身绝不会超过 readyTimeout。
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			httpx.WriteProblem(w, r, &httpx.Problem{
				Status: http.StatusServiceUnavailable,
				Title:  "Service Unavailable",
				Detail: "数据库不可用",
			}, nil)
			return
		}
		httpx.WriteJSON(w, r, http.StatusOK, map[string]any{
			keyStatus:  "ready",
			keyVersion: info.Version,
		})
	})
}
