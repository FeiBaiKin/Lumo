package search

import (
	"context"
	"fmt"
	"time"

	"github.com/uptrace/bun"

	"github.com/FeiBaiKin/lumo/internal/content"
)

// publicFilter 是前台可见性条件，与主题前台保持逐字一致：
// 两处若各写各的，搜索就可能漏出草稿或私密内容。
const publicFilter = `p.status = 'published' AND p.visibility = 'public'`

// staleFilter 是「索引落后于内容」的判定：没有索引行，或索引所依据的版本已经过时。
const staleFilter = `s.post_id IS NULL OR s.indexed_at < p.updated_at`

// Store 负责索引的读写。
type Store struct {
	db *bun.DB
}

// NewStore 构造 Store。
func NewStore(db *bun.DB) *Store { return &Store{db: db} }

// Doc 是一条待索引的内容。
type Doc struct {
	ID        int64     `bun:"id"`
	Title     string    `bun:"title"`
	Excerpt   string    `bun:"excerpt"`
	Content   string    `bun:"content"`
	UpdatedAt time.Time `bun:"updated_at"`
}

// Hit 是一条搜索结果。
type Hit struct {
	ID          int64      `bun:"id"           json:"id"`
	Type        string     `bun:"type"         json:"type" enum:"post,page"`
	Title       string     `bun:"title"        json:"title"`
	Slug        string     `bun:"slug"         json:"slug"`
	Excerpt     string     `bun:"excerpt"      json:"excerpt"`
	PublishedAt *time.Time `bun:"published_at" json:"publishedAt"`
	Score       float64    `bun:"score"        json:"score" doc:"相关度，只在同一次查询内可比"`
}

// Stats 是索引的进度快照。
type Stats struct {
	Total   int `json:"total"   doc:"内容总数"`
	Indexed int `json:"indexed" doc:"已建索引的条数"`
	Pending int `json:"pending" doc:"索引落后于内容、等待重建的条数"`
}

// Stale 取出索引落后于内容的行，最多 limit 条。
//
// 不排序：调用方会一批批取到取空为止，先处理哪些并不重要，而 ORDER BY 会平白
// 多一次排序——这条查询每两秒就要跑一次。
func (s *Store) Stale(ctx context.Context, limit int) ([]Doc, error) {
	rows := []Doc{}
	err := s.db.NewRaw(
		`SELECT p.id, p.title, p.excerpt, p.content, p.updated_at
		   FROM posts AS p
		   LEFT JOIN post_search AS s ON s.post_id = p.id
		  WHERE `+staleFilter+`
		  LIMIT ?`, limit).Scan(ctx, &rows)
	if err != nil {
		return nil, fmt.Errorf("查询待索引内容: %w", err)
	}
	return rows, nil
}

// Index 为一条内容写入索引。
//
// indexed_at 写的是这次读到的 updated_at 而不是 NOW(6)：若内容在读出之后又被改过，
// 它的 updated_at 会更大，这一行仍然算过期，下一轮自然会重建。
func (s *Store) Index(ctx context.Context, row *Doc) error {
	title := IndexText(row.Title)
	excerpt := IndexText(row.Excerpt)
	// 正文存的是渲染后的 HTML，直接切词会把标签名与类名一起收进索引。
	body := IndexText(content.StripTags(row.Content))

	_, err := s.db.NewRaw(
		`INSERT INTO post_search (post_id, title_tokens, excerpt_tokens, body_tokens, indexed_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		    title_tokens = ?, excerpt_tokens = ?, body_tokens = ?, indexed_at = ?`,
		row.ID, title, excerpt, body, row.UpdatedAt,
		title, excerpt, body, row.UpdatedAt,
	).Exec(ctx)
	if err != nil {
		return fmt.Errorf("写入索引 (id=%d): %w", row.ID, err)
	}
	return nil
}

// MarkAllStale 清空索引，返回待重建的条数。切词规则改动后用它整体重建。
func (s *Store) MarkAllStale(ctx context.Context) (int, error) {
	if _, err := s.db.NewRaw(`DELETE FROM post_search`).Exec(ctx); err != nil {
		return 0, fmt.Errorf("清空索引: %w", err)
	}
	var pending int
	if err := s.db.NewRaw(`SELECT count(*) FROM posts`).Scan(ctx, &pending); err != nil {
		return 0, fmt.Errorf("统计待重建条数: %w", err)
	}
	return pending, nil
}

// Stats 返回索引进度。
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var out Stats
	err := s.db.NewRaw(
		`SELECT count(*) AS total,
		        count(s.post_id) AS indexed,
		        COALESCE(SUM(CASE WHEN `+staleFilter+` THEN 1 ELSE 0 END), 0) AS pending
		   FROM posts AS p
		   LEFT JOIN post_search AS s ON s.post_id = p.id`).
		Scan(ctx, &out.Total, &out.Indexed, &out.Pending)
	if err != nil {
		return Stats{}, fmt.Errorf("统计索引进度: %w", err)
	}
	return out, nil
}

// Search 按相关度分页返回命中的内容，只包含前台可见的条目。
//
// required / scored 由调用方经 BooleanQuery 生成，空串时不应走到这里。
func (s *Store) Search(ctx context.Context, required, scored string, types []string, limit, offset int) (
	[]Hit, int, error,
) {
	const from = `FROM post_search AS s JOIN posts AS p ON p.id = s.post_id`
	where := `WHERE MATCH(s.title_tokens, s.excerpt_tokens, s.body_tokens) AGAINST (? IN BOOLEAN MODE) AND ` + publicFilter
	whereArgs := []any{required}
	if len(types) > 0 {
		where += ` AND p.type IN (?)`
		whereArgs = append(whereArgs, bun.List(types))
	}

	var total int
	if err := s.db.NewRaw(`SELECT count(*) `+from+` `+where, whereArgs...).Scan(ctx, &total); err != nil {
		return nil, 0, fmt.Errorf("统计搜索结果: %w", err)
	}
	if total == 0 {
		return []Hit{}, 0, nil
	}

	// 按标题 1.0、摘要 0.4、正文 0.1 加权，并用 rank/(rank+1) 归一化到 (0, 1)。
	const rawRank = `(MATCH(s.title_tokens) AGAINST (? IN BOOLEAN MODE) * 1.0 + ` +
		`MATCH(s.excerpt_tokens) AGAINST (? IN BOOLEAN MODE) * 0.4 + ` +
		`MATCH(s.body_tokens) AGAINST (? IN BOOLEAN MODE) * 0.1)`
	hits := []Hit{}
	listSQL := `SELECT p.id, p.type, p.title, p.slug, p.excerpt, p.published_at,
	                   (` + rawRank + ` / (` + rawRank + ` + 1.0)) AS score
	            ` + from + ` ` + where + `
	             ORDER BY score DESC, p.published_at DESC, p.id DESC
	             LIMIT ? OFFSET ?`
	listArgs := make([]any, 0, 6+len(whereArgs)+2)
	listArgs = append(listArgs, scored, scored, scored, scored, scored, scored)
	listArgs = append(listArgs, whereArgs...)
	listArgs = append(listArgs, limit, offset)
	if err := s.db.NewRaw(listSQL, listArgs...).Scan(ctx, &hits); err != nil {
		return nil, 0, fmt.Errorf("查询搜索结果: %w", err)
	}
	return hits, total, nil
}
