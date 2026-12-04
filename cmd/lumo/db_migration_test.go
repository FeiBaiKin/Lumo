package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/FeiBaiKin/lumo/internal/account"
	"github.com/FeiBaiKin/lumo/internal/app"
	"github.com/FeiBaiKin/lumo/internal/config"
	"github.com/FeiBaiKin/lumo/internal/content"
	"github.com/FeiBaiKin/lumo/internal/database"
	"github.com/FeiBaiKin/lumo/internal/extension"
	"github.com/FeiBaiKin/lumo/internal/favorite"
	"github.com/FeiBaiKin/lumo/internal/install"
	"github.com/FeiBaiKin/lumo/internal/menu"
	"github.com/FeiBaiKin/lumo/internal/migrate"
	"github.com/FeiBaiKin/lumo/internal/taxonomy"
	"github.com/FeiBaiKin/lumo/internal/testdb"
	"github.com/FeiBaiKin/lumo/internal/theme"
)

// TestMySQLStorePaths 覆盖迁移至 MySQL / MariaDB 后的关键存储路径：
// 分类生成列唯一约束与删父迁移、内容定时发布与修订清理、一次性令牌原子消费、
// 收藏幂等写入、菜单整树替换、扩展 JSON_CONTAINS 筛选、归档时区与安装探针。
func TestMySQLStorePaths(t *testing.T) {
	s := newTestSite(t)
	ctx := context.Background()
	db := s.site.application.DB().DB
	adminUser := s.createUser(t, "admin", "super-admin")
	admin := s.client(t)
	mustStatus(t, "管理员登录", admin.login("admin", "password-admin"), http.StatusOK, nil)

	t.Run("分类同级大小写不敏感唯一与删父迁移", func(t *testing.T) {
		store := taxonomy.NewStore(db)
		root := &taxonomy.Category{Name: "Tech", Slug: "tech"}
		if err := store.CreateCategory(ctx, root); err != nil {
			t.Fatalf("建根分类: %v", err)
		}
		dup := &taxonomy.Category{Name: "tech", Slug: "tech-2"}
		if err := store.CreateCategory(ctx, dup); !errors.Is(err, taxonomy.ErrNameTaken) {
			t.Fatalf("根分类重名应返回 ErrNameTaken，得到 %v", err)
		}
		child := &taxonomy.Category{ParentID: &root.ID, Name: "Go", Slug: "go"}
		if err := store.CreateCategory(ctx, child); err != nil {
			t.Fatalf("建子分类: %v", err)
		}
		if err := store.DeleteCategory(ctx, root.ID); err != nil {
			t.Fatalf("删父分类并迁移子分类: %v", err)
		}
		moved, err := store.GetCategory(ctx, child.ID)
		if err != nil || moved.ParentID != nil {
			t.Fatalf("子分类应提升为根分类，得到 %+v, %v", moved, err)
		}
	})

	t.Run("内容定时发布与超上限修订清理", func(t *testing.T) {
		store := content.NewStore(db, s.site.core.Users)
		past := time.Now().UTC().Add(-time.Minute)
		p := &content.Post{
			Type: content.TypePost, Title: "定时文章", Slug: "sched-post",
			Status: content.StatusScheduled, Visibility: content.VisibilityPublic,
			RawType: content.RawHTML, Raw: "<p>v0</p>", Content: "<p>v0</p>",
			AuthorID: adminUser.ID, PublishedAt: &past,
		}
		if err := store.Create(ctx, p, nil, nil); err != nil {
			t.Fatalf("创建定时文章: %v", err)
		}
		for i := range content.RevisionsKept + 3 {
			p.Title = "定时文章"
			p.Raw = "<p>rev</p>"
			p.Content = "<p>rev</p>"
			if err := store.Update(ctx, p, nil, nil, true, adminUser.ID); err != nil {
				t.Fatalf("第 %d 次保存修订: %v", i, err)
			}
		}
		revs, err := store.Revisions(ctx, p.ID)
		if err != nil || len(revs) != content.RevisionsKept {
			t.Fatalf("修订应裁剪为 %d 版，得到 %d, %v", content.RevisionsKept, len(revs), err)
		}

		published, err := store.PublishDue(ctx)
		if err != nil || len(published) != 1 || published[0].ID != p.ID {
			t.Fatalf("PublishDue 应推进 1 篇，得到 %+v, %v", published, err)
		}
		again, err := store.PublishDue(ctx)
		if err != nil || len(again) != 0 {
			t.Fatalf("再次 PublishDue 应为 0，得到 %+v, %v", again, err)
		}

		// 验证同类型 slug 冲突映射到 ErrSlugTaken
		dup := &content.Post{
			Type: content.TypePost, Title: "重名", Slug: "sched-post",
			Status: content.StatusDraft, Visibility: content.VisibilityPublic,
			RawType: content.RawHTML, AuthorID: adminUser.ID,
		}
		if err := store.Create(ctx, dup, nil, nil); !errors.Is(err, content.ErrSlugTaken) {
			t.Fatalf("重复 slug 应返回 ErrSlugTaken，得到 %v", err)
		}
	})

	t.Run("一次性令牌原子消费", func(t *testing.T) {
		tokens := account.NewTokenStore(db)
		plain, err := tokens.Issue(ctx, adminUser.ID, account.PurposeResetPassword, time.Hour)
		if err != nil {
			t.Fatalf("签发令牌: %v", err)
		}
		uid, err := tokens.Check(ctx, plain, account.PurposeResetPassword)
		if err != nil || uid != adminUser.ID {
			t.Fatalf("查验令牌: %d, %v", uid, err)
		}
		uid, err = tokens.Consume(ctx, plain, account.PurposeResetPassword)
		if err != nil || uid != adminUser.ID {
			t.Fatalf("消费令牌: %d, %v", uid, err)
		}
		if _, err := tokens.Consume(ctx, plain, account.PurposeResetPassword); !errors.Is(err, account.ErrInvalidToken) {
			t.Fatalf("重复消费应返回 ErrInvalidToken，得到 %v", err)
		}
	})

	t.Run("收藏幂等与菜单整树替换与扩展筛选", func(t *testing.T) {
		posts := content.NewStore(db, s.site.core.Users)
		p, err := posts.GetBySlug(ctx, content.TypePost, "sched-post")
		if err != nil {
			t.Fatal(err)
		}

		favs := favorite.NewStore(db)
		added, err := favs.Add(ctx, adminUser.ID, p.ID)
		if err != nil || !added {
			t.Fatalf("首次收藏应返回 true，得到 %v, %v", added, err)
		}
		added, err = favs.Add(ctx, adminUser.ID, p.ID)
		if err != nil || added {
			t.Fatalf("重复收藏应返回 false，得到 %v, %v", added, err)
		}
		ids, total, err := favs.FavoritePostIDs(ctx, adminUser.ID, 10, 0)
		if err != nil || total != 1 || len(ids) != 1 || ids[0] != p.ID {
			t.Fatalf("收藏列表不对: %v %d %v", ids, total, err)
		}

		menus := menu.NewStore(db)
		m := &menu.Menu{Name: "主导航", Slug: "main-nav"}
		if createErr := menus.Create(ctx, m); createErr != nil {
			t.Fatalf("创建菜单: %v", createErr)
		}
		items := []menu.Item{
			{Label: "首页", Type: menu.TypeCustom, URL: "/", Position: 0, Visible: true},
			{Label: "文章", Type: menu.TypePost, TargetID: &p.ID, Position: 0, Visible: true},
		}
		if replaceErr := menus.ReplaceItems(ctx, m.ID, items, []int{-1, 0}); replaceErr != nil {
			t.Fatalf("替换菜单条目: %v", replaceErr)
		}
		gotItems, err := menus.Items(ctx, m.ID)
		if err != nil || len(gotItems) != 2 || gotItems[1].ParentID == nil || *gotItems[1].ParentID != gotItems[0].ID {
			t.Fatalf("菜单层级不对: %+v, %v", gotItems, err)
		}

		exts := extension.NewStore(db)
		e := &extension.Extension{
			APIGroup: "demo.example.com", Version: "v1", Kind: "Widget", Name: "w1",
			Spec: map[string]any{"enabled": true, "rank": 7},
		}
		if createErr := exts.Create(ctx, e); createErr != nil {
			t.Fatalf("写入扩展记录: %v", createErr)
		}
		list, extTotal, err := exts.List(ctx, &extension.ListParams{
			Group: "demo.example.com", Version: "v1", Resource: "widgets",
			Match: map[string]any{"enabled": true},
		})
		if err != nil || extTotal != 1 || len(list) != 1 || list[0].Name != "w1" {
			t.Fatalf("JSON_CONTAINS 查询失败: %+v %d %v", list, extTotal, err)
		}
	})

	t.Run("主题归档与关联查询", func(t *testing.T) {
		ts := theme.NewStore(db)
		shanghai, _ := time.LoadLocation("Asia/Shanghai")
		ts.UseTimezone(func(context.Context) *time.Location { return shanghai })

		months, err := ts.ArchivesByMonth(ctx)
		if err != nil || len(months) == 0 {
			t.Fatalf("按月归档失败: %+v, %v", months, err)
		}
		archivePosts, total, err := ts.PostsByArchive(ctx, months[0].Year, months[0].Month, 1, 10)
		if err != nil || total == 0 || len(archivePosts) == 0 {
			t.Fatalf("按归档查文章失败: %+v, %d, %v", archivePosts, total, err)
		}
		if _, err := ts.PopularPosts(ctx, 5); err != nil {
			t.Fatalf("热门文章失败: %v", err)
		}
		if _, err := ts.RelatedPosts(ctx, archivePosts[0].ID, 5); err != nil {
			t.Fatalf("相关文章失败: %v", err)
		}
		if _, _, err := ts.AdjacentPosts(ctx, archivePosts[0].ID, archivePosts[0].PublishedAt); err != nil {
			t.Fatalf("上下篇失败: %v", err)
		}
	})
}

// TestInstallProbeAndMigrationRoundTrip 验证安装向导数据库探针与全部 21 个迁移的 Up / Down 可逆性。
func TestInstallProbeAndMigrationRoundTrip(t *testing.T) {
	dsn := testdb.DSN(t)
	ctx := context.Background()

	// 1. 空库探针：应能读出版本与编码，且 ExistingUsers == -1
	svc := install.New(install.Options{Config: config.Default(), DataDir: t.TempDir()})
	info, err := svc.TestDatabase(ctx, install.DatabaseInput{DSN: dsn})
	if err != nil {
		t.Fatalf("测试空库连接失败: %v", err)
	}
	if info.ServerVersion == "" || info.Database == "" || info.Encoding == "" || info.ExistingUsers != -1 {
		t.Fatalf("空库探针结果不对: %+v", info)
	}

	// 2. 全量 Up 后逆序 Down 再 Up，验证所有迁移脚本语法无误
	cfg := config.Default()
	cfg.Database.DSN = dsn
	db, err := database.Open(ctx, cfg.Database, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	application := app.New(&app.Options{Config: cfg, DB: db})
	if regErr := application.Register(modules()...); regErr != nil {
		t.Fatal(regErr)
	}
	sources := migrationSources(application)
	migrator, err := migrate.New(db.SQLDB(), sources, nil)
	if err != nil {
		t.Fatal(err)
	}
	if upErr := migrator.Up(ctx); upErr != nil {
		t.Fatalf("首次 Up 失败: %v", upErr)
	}

	// 迁移后再次探针：users 表已存在，ExistingUsers 应为 0
	infoAfter, err := svc.TestDatabase(ctx, install.DatabaseInput{DSN: dsn})
	if err != nil || infoAfter.ExistingUsers != 0 {
		t.Fatalf("迁移后探针结果不对: %+v, %v", infoAfter, err)
	}

	// 逆序回滚全部迁移
	for i := len(sources) - 1; i >= 0; i-- {
		src := sources[i].Name
		for {
			v, verErr := migrator.Version(ctx, src)
			if verErr != nil {
				t.Fatalf("读取 %s 版本: %v", src, verErr)
			}
			if v == 0 {
				break
			}
			if downErr := migrator.Down(ctx, src); downErr != nil {
				t.Fatalf("回滚 %s（当前版本 %d）失败: %v", src, v, downErr)
			}
		}
	}

	// 再次全量 Up 确认干净可重入
	if upErr := migrator.Up(ctx); upErr != nil {
		t.Fatalf("回滚后重新 Up 失败: %v", upErr)
	}
}
