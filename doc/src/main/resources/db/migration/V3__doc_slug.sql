ALTER TABLE doc
    ADD COLUMN slug VARCHAR(64) NULL COMMENT '公开页短码，同域 /p/{slug}' AFTER title;

UPDATE doc SET slug = CONCAT('d', id) WHERE slug IS NULL OR slug = '';

ALTER TABLE doc
    MODIFY COLUMN slug VARCHAR(64) NOT NULL COMMENT '公开页短码，同域 /p/{slug}',
    ADD UNIQUE KEY uk_doc_slug (slug);

ALTER TABLE doc
    MODIFY COLUMN body MEDIUMTEXT NULL COMMENT 'HTML 正文（完整页面或片段）';
