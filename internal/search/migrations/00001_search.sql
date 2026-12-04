-- +goose Up
-- 全文搜索索引。切词在 Go 侧完成（二元组并加固定前缀，见 tokenize.go），
-- 绕开 InnoDB 默认最小词长与英文停用词表，无需修改 my.cnf 或安装外部插件。
-- 标题、摘要、正文分列建 FULLTEXT 索引，检索时按三列加权排序。

CREATE TABLE post_search (
    -- 随内容删除而消失，不留孤儿行
    post_id        BIGINT      PRIMARY KEY,
    title_tokens   MEDIUMTEXT  NOT NULL,
    excerpt_tokens MEDIUMTEXT  NOT NULL,
    body_tokens    LONGTEXT    NOT NULL,
    -- 建索引时所依据的 posts.updated_at；比它新的修改即为待重建
    indexed_at     DATETIME(6) NOT NULL,

    CONSTRAINT post_search_post_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    FULLTEXT KEY post_search_title_ft (title_tokens),
    FULLTEXT KEY post_search_excerpt_ft (excerpt_tokens),
    FULLTEXT KEY post_search_body_ft (body_tokens),
    FULLTEXT KEY post_search_all_ft (title_tokens, excerpt_tokens, body_tokens)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS post_search;
