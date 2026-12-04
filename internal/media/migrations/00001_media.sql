-- +goose Up
-- 附件。

CREATE TABLE media (
    id            BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    -- 存储用的随机化文件名，不含目录；原始名只作展示，永远不参与路径拼接
    filename      VARCHAR(128)  NOT NULL,
    original_name VARCHAR(512)  NOT NULL,
    mime          VARCHAR(128)  NOT NULL,
    -- 由 MIME 推导的粗分类，落库以便直接按等值条件筛选与建索引
    kind          VARCHAR(32)   NOT NULL,
    size          BIGINT        NOT NULL,
    -- 图片的原始像素尺寸；非图片与未解码的图片（如 SVG）为 0
    width         INT           NOT NULL DEFAULT 0,
    height        INT           NOT NULL DEFAULT 0,
    -- 写入时所用的存储驱动与对象键：切换驱动后旧记录仍能定位到原文件
    driver        VARCHAR(32)   NOT NULL,
    storage_key   VARCHAR(255)  NOT NULL,
    url           VARCHAR(1024) NOT NULL,
    -- 缩略图数组：[{name,key,url,width,height,size}]
    thumbnails    JSON          NOT NULL DEFAULT (JSON_ARRAY()),
    -- 原文件的 SHA-256，供去重与完整性核对
    checksum      VARCHAR(64)   NOT NULL DEFAULT '',
    uploader_id   BIGINT        NOT NULL,
    alt           VARCHAR(512)  NOT NULL DEFAULT '',
    title         VARCHAR(256)  NOT NULL DEFAULT '',
    created_at    DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at    DATETIME(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    CONSTRAINT media_uploader_fkey FOREIGN KEY (uploader_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT media_kind_check CHECK (kind IN ('image', 'video', 'audio', 'document', 'other')),
    CONSTRAINT media_driver_format CHECK (driver COLLATE utf8mb4_bin REGEXP '^[a-z0-9-]{1,32}$'),
    CONSTRAINT media_size_check CHECK (size >= 0),
    CONSTRAINT media_dimensions_check CHECK (width >= 0 AND height >= 0),
    -- 文件名与对象键的形态在库层面再设一道防线
    CONSTRAINT media_filename_format CHECK (filename COLLATE utf8mb4_bin REGEXP '^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$'),
    CONSTRAINT media_storage_key_format CHECK (storage_key COLLATE utf8mb4_bin REGEXP '^[A-Za-z0-9][A-Za-z0-9._/-]{0,254}$'),
    CONSTRAINT media_storage_key_no_dotdot CHECK (INSTR(storage_key, '..') = 0),
    CONSTRAINT media_thumbnails_is_array CHECK (JSON_TYPE(thumbnails) = 'ARRAY')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 同一驱动内对象键唯一：随机键重复即视为冲突，宁可失败也不覆盖既有文件
CREATE UNIQUE INDEX media_storage_key_key ON media (driver, storage_key);
-- 附件库默认按上传时间倒序浏览
CREATE INDEX media_created_idx ON media (created_at DESC, id DESC);
CREATE INDEX media_kind_idx ON media (kind, created_at DESC);
CREATE INDEX media_uploader_idx ON media (uploader_id, created_at DESC);
CREATE INDEX media_checksum_idx ON media (checksum);

-- +goose Down
DROP TABLE media;
