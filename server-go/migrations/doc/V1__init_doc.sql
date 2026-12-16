CREATE TABLE IF NOT EXISTS doc (
    id         BIGINT       NOT NULL COMMENT '雪花主键',
    owner_id   BIGINT       NOT NULL COMMENT '主人用户编号，只信网关用户',
    title      VARCHAR(200) NOT NULL COMMENT '标题',
    body       MEDIUMTEXT   NULL COMMENT '正文，可空',
    version    INT          NOT NULL DEFAULT 1 COMMENT '乐观版本，从 1 起',
    created_by BIGINT       NULL,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by BIGINT       NULL,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted    TINYINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    KEY idx_doc_owner_id (owner_id, id)
) COMMENT '文档工作台';