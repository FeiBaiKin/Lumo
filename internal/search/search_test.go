package search_test

import (
	"context"
	"testing"
	"time"

	"github.com/FeiBaiKin/lumo/internal/account"
	"github.com/FeiBaiKin/lumo/internal/api"
	"github.com/FeiBaiKin/lumo/internal/auth"
	"github.com/FeiBaiKin/lumo/internal/content"
	"github.com/FeiBaiKin/lumo/internal/migrate"
	"github.com/FeiBaiKin/lumo/internal/search"
	"github.com/FeiBaiKin/lumo/internal/taxonomy"
	"github.com/FeiBaiKin/lumo/internal/testdb"
	"github.com/FeiBaiKin/lumo/migrations"
)

func openSearchDB(t *testing.T) (store *search.Store, svc *search.Service, posts *content.Store, authorID int64) {
	t.Helper()
	db := testdb.Open(t)
	sources := []migrate.Source{
		{Name: migrate.CoreName, FS: migrations.FS},
		{Name: account.Name, FS: account.New().Migrations()},
		{Name: taxonomy.Name, FS: taxonomy.New().Migrations()},
		{Name: content.Name, FS: content.New().Migrations()},
		{Name: search.Name, FS: search.New().Migrations()},
	}
	migrator, err := migrate.New(db.SQLDB(), sources, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if upErr := migrator.Up(ctx); upErr != nil {
		t.Fatalf("迁移失败: %v", upErr)
	}

	users := auth.NewStore(db.DB)
	if seedErr := users.SeedRoles(ctx); seedErr != nil {
		t.Fatal(seedErr)
	}
	u, err := users.CreateUser(ctx, &auth.CreateUserParams{
		Username: "author", Email: "author@example.com", Password: "password-author",
		Roles: []string{"super-admin"}, EmailVerified: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	store = search.NewStore(db.DB)
	return store, search.NewService(store, nil), content.NewStore(db.DB, users), u.ID
}

func TestSearchFullText(t *testing.T) {
	store, svc, posts, authorID := openSearchDB(t)
	ctx := context.Background()
	now := time.Now().UTC()

	mustPost := func(slug, title, excerpt, body string, status content.Status, vis content.Visibility) *content.Post {
		t.Helper()
		p := &content.Post{
			Type: content.TypePost, Title: title, Slug: slug, Status: status, Visibility: vis,
			RawType: content.RawHTML, Raw: body, Content: body, Excerpt: excerpt,
			AuthorID: authorID, PublishedAt: &now,
		}
		if err := posts.Create(ctx, p, nil, nil); err != nil {
			t.Fatal(err)
		}
		return p
	}

	pTitle := mustPost("p-title", "全文搜索与 Go 实践", "简要介绍", "<p>京都的东京饭店故事</p>", content.StatusPublished, content.VisibilityPublic)
	pTokyo := mustPost("p-tokyo", "东京都旅行笔记", "日本游记", "<p>这是一篇关于 the 和 a 的游记</p>", content.StatusPublished, content.VisibilityPublic)
	pBody := mustPost("p-body", "日常记录", "随便写写", "<p>正文里提到了全文搜索的实现细节</p>", content.StatusPublished, content.VisibilityPublic)
	_ = mustPost("p-draft", "东京都草稿", "不可见", "<p>全文搜索</p>", content.StatusDraft, content.VisibilityPublic)
	_ = mustPost("p-private", "东京都私密", "不可见", "<p>全文搜索</p>", content.StatusPublished, content.VisibilityPrivate)

	// 对账建索引
	docs, err := store.Stale(ctx, 50)
	if err != nil || len(docs) != 5 {
		t.Fatalf("应查出 5 条待索引内容，得到 %d, %v", len(docs), err)
	}
	for i := range docs {
		if indexErr := store.Index(ctx, &docs[i]); indexErr != nil {
			t.Fatal(indexErr)
		}
	}
	stats, err := svc.Stats(ctx)
	if err != nil || stats.Total != 5 || stats.Indexed != 5 || stats.Pending != 0 {
		t.Fatalf("索引统计不对: %+v, %v", stats, err)
	}

	// 1. CJK 短语相邻匹配：「东京都」只命中 pTokyo，不误中「京都的东京饭店」，且过滤掉草稿与私密
	res, err := svc.Search(ctx, &search.Params{Query: "东京都", Page: api.PageParams{Page: 1, Size: 10}})
	if err != nil || res.Total != 1 || res.Hits[0].ID != pTokyo.ID {
		t.Fatalf("搜索「东京都」期望仅命中 %d，实际 %+v, %v", pTokyo.ID, res, err)
	}

	// 2. 标题权重高于正文：「全文搜索」pTitle 排在 pBody 之前
	res, err = svc.Search(ctx, &search.Params{Query: "全文搜索", Page: api.PageParams{Page: 1, Size: 10}})
	if err != nil || res.Total != 2 || res.Hits[0].ID != pTitle.ID || res.Hits[1].ID != pBody.ID {
		t.Fatalf("标题命中应排第一: 期望 [%d, %d]，实际 %+v, %v", pTitle.ID, pBody.ID, res, err)
	}

	// 3. 单字 CJK 前缀匹配
	res, err = svc.Search(ctx, &search.Params{Query: "全", Page: api.PageParams{Page: 1, Size: 10}})
	if err != nil || res.Total != 2 {
		t.Fatalf("单字搜索「全」期望命中 2 篇，实际 %+v, %v", res, err)
	}

	// 4. 短拉丁词（go）与英文停用词（the / a）均能命中
	res, err = svc.Search(ctx, &search.Params{Query: "go", Page: api.PageParams{Page: 1, Size: 10}})
	if err != nil || res.Total != 1 || res.Hits[0].ID != pTitle.ID {
		t.Fatalf("短词「go」期望命中 %d，实际 %+v, %v", pTitle.ID, res, err)
	}
	res, err = svc.Search(ctx, &search.Params{Query: "the a", Page: api.PageParams{Page: 1, Size: 10}})
	if err != nil || res.Total != 1 || res.Hits[0].ID != pTokyo.ID {
		t.Fatalf("停用词「the a」期望命中 %d，实际 %+v, %v", pTokyo.ID, res, err)
	}

	// 5. 跨列多段查询（标题含「全文搜索」+ 正文含「饭店」）
	res, err = svc.Search(ctx, &search.Params{Query: "全文搜索 饭店", Page: api.PageParams{Page: 1, Size: 10}})
	if err != nil || res.Total != 1 || res.Hits[0].ID != pTitle.ID || res.Hits[0].Score <= 0 {
		t.Fatalf("跨列搜索期望命中 %d 且得分 > 0，实际 %+v, %v", pTitle.ID, res, err)
	}

	// 6. 重建标记
	pending, err := svc.Reindex(ctx)
	if err != nil || pending != 5 {
		t.Fatalf("Reindex 期望返回 5，实际 %d, %v", pending, err)
	}
}
