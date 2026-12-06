// Package theme 提供主题系统：模板引擎、主题包加载、前台路由与主题设置。
//
// 主题存放在外部 themes 目录下（亦可经后台上传 zip 包安装），切换后立即生效。
// 模板引擎使用 html/template 做上下文感知转义，配合 layout / partial 约定与函数库。
package theme

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/FeiBaiKin/lumo/internal/app"
	"github.com/FeiBaiKin/lumo/internal/auth/perm"
	"github.com/FeiBaiKin/lumo/internal/favorite"
	"github.com/FeiBaiKin/lumo/internal/search"
	"github.com/FeiBaiKin/lumo/internal/settings"
)

func devModeEnabled() bool {
	enabled, err := strconv.ParseBool(os.Getenv(EnvDevMode))
	return err == nil && enabled
}

//go:embed migrations/*.sql
var migrationFS embed.FS

// Name 是模块名，也是迁移版本表的后缀（goose_db_version_theme）。
const Name = "theme"

// EnvDevMode 开启主题开发模式：模板改动自动重载、静态资源不缓存。
const EnvDevMode = "LUMO_THEME_DEV"

// Module 是主题模块。
type Module struct {
	registry *Registry
	store    *Store
	settings *SettingsStore
	state    *StateStore
	renderer *Renderer
	frontend *Frontend
	logger   *slog.Logger
	root     string
	devMode  bool
}

// New 构造模块。
func New() *Module { return &Module{} }

// Name 实现 app.Module。
func (m *Module) Name() string { return Name }

// Register 实现 app.Module：只做装配，不访问数据库。
func (m *Module) Register(a *app.App) error {
	cfg := a.Config()
	m.logger = a.Logger().With(slog.String("module", Name))
	m.root = cfg.ThemesDir
	if m.root == "" {
		m.root = filepath.Join(cfg.DataDir, "themes")
	}
	m.devMode = devModeEnabled()

	registry := NewRegistry(&RegistryOptions{
		Root:    m.root,
		Logger:  m.logger,
		DevMode: m.devMode,
	})
	m.registry = registry

	if db := a.DB(); db != nil {
		m.store = NewStore(db.DB)
		m.store.shared = newSharedCache()
		db.AddQueryHook(writeHook{cache: m.store.shared})
		m.settings = NewSettingsStore(db.DB)
		m.state = NewStateStore(db.DB)
		if searcher := search.From(a); searcher != nil {
			m.store.UseSearcher(searcher)
		}
		if favorites := favorite.From(a); favorites != nil {
			m.store.UseFavorites(favorites)
		}
		m.store.UseExcerptFilter(a.Frontend().StripShortcodes)
	}
	m.renderer = NewRenderer(&RendererOptions{
		Registry: registry,
		Store:    m.store,
		Settings: settings.From(a),
		Themes:   m.settings,
		Logger:   m.logger,
		Plugins:  a.Frontend(),
	})
	if m.store != nil {
		m.store.UseTimezone(m.renderer.Location)
	}
	m.frontend = NewFrontend(m.renderer, m.store, a.Events())

	a.Provide(Name, m)
	return nil
}

// Migrations 实现 app.Migrator。
func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		panic("theme: 迁移目录不存在: " + err.Error())
	}
	return sub
}

// Permissions 实现 app.PermissionProvider。
func (m *Module) Permissions() []app.Permission { return nil }

// Routes 实现 app.RouteProvider：挂载 Console 管理接口。
func (m *Module) Routes(r app.Router) {
	if m.store == nil {
		return
	}
	NewHandler(m).Register(r.Console(), r.Public())
}

// Start 实现 app.Starter：扫描外部主题目录并恢复启用项。
func (m *Module) Start(ctx context.Context) error {
	if err := os.MkdirAll(m.root, themeDirPerm); err != nil {
		return err
	}
	if err := m.registry.LoadInstalled(); err != nil {
		return err
	}
	if broken := m.registry.Broken(); len(broken) > 0 {
		for name, reason := range broken {
			m.logger.Warn("主题不可用", slog.String("theme", name), slog.String("reason", reason))
		}
	}

	if m.state != nil {
		active, err := m.state.Active(ctx)
		if err != nil {
			return err
		}
		if active != "" {
			if err := m.registry.Activate(active); err != nil {
				fallback := m.registry.EnsureActive()
				m.logger.Warn("启用的主题不可用，已自动切换",
					slog.String("theme", active), slog.String("fallback", fallback))
			}
		} else {
			m.registry.EnsureActive()
		}
	} else {
		m.registry.EnsureActive()
	}

	if m.registry.Active() == nil {
		m.logger.Warn("未发现任何已安装主题，前台页面将显示引导提示", slog.String("dir", m.root))
	} else {
		m.logger.Info("主题系统就绪",
			slog.String("active", m.registry.ActiveName()),
			slog.String("dir", m.root),
			slog.Int("installed", len(m.registry.List())),
			slog.Bool("devMode", m.devMode))
	}

	if m.devMode {
		go m.registry.Watch(ctx)
	}
	return nil
}

// MountFrontend 把访客前台路由与主题静态资源挂到根路由上。
func (m *Module) MountFrontend(r chi.Router, optional func(http.Handler) http.Handler) {
	if m.store == nil {
		return
	}
	r.Mount(AssetsPath, compressAssets(m.registry.AssetsHandler()))

	compressHTML := middleware.Compress(compressLevel, "text/html")
	r.Group(func(g chi.Router) {
		g.Use(compressHTML)
		if optional != nil {
			g.Use(optional)
		}
		m.frontend.Mount(g)
	})

	notFound := http.Handler(m.frontend.NotFoundHandler())
	if optional != nil {
		notFound = optional(notFound)
	}
	r.NotFound(compressHTML(notFound).ServeHTTP)
}

const compressLevel = 5

func compressAssets(next http.Handler) http.Handler {
	compressed := middleware.Compress(compressLevel,
		"text/css", "text/javascript", "application/javascript", "image/svg+xml")(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch path.Ext(r.URL.Path) {
		case ".css", ".js", ".mjs", ".svg":
			r.Header.Del("Range")
			compressed.ServeHTTP(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// Registry 返回主题注册表，供其他模块与测试取用。
func (m *Module) Registry() *Registry { return m.registry }

// Renderer 返回页面渲染器。
func (m *Module) Renderer() *Renderer { return m.renderer }

// Frontend 返回前台处理器。
func (m *Module) Frontend() *Frontend { return m.frontend }

// From 取回主题模块；未装配时返回 nil。
func From(a *app.App) *Module {
	if a == nil {
		return nil
	}
	v, ok := a.Lookup(Name)
	if !ok {
		return nil
	}
	mod, _ := v.(*Module)
	return mod
}

// Permission 是本模块相关操作所需的权限。
const Permission = perm.ThemesManage

// Navigation 实现 app.NavigationProvider。
func (m *Module) Navigation() app.Navigation {
	return app.Navigation{Items: []app.NavItem{{
		Key: "themes", Label: "主题", Path: "/themes", Icon: "palette",
		Group: app.NavGroupAppearance, Order: 10, Permission: Permission.String(),
		Keywords: "themes zhuti",
	}}}
}
