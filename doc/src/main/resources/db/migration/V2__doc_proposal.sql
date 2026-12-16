CREATE TABLE IF NOT EXISTS doc_proposal (
    id           BIGINT       NOT NULL COMMENT '雪花主键',
    doc_id       BIGINT       NOT NULL COMMENT '目标文档',
    proposer_id  BIGINT       NOT NULL COMMENT '提议人，取网关用户',
    new_body     MEDIUMTEXT   NOT NULL COMMENT '建议正文，未落库到 doc',
    base_version INT          NOT NULL COMMENT '提议时基于的文档版本',
    status       TINYINT      NOT NULL DEFAULT 1 COMMENT '1 待确认 2 已接受 3 已拒绝',
    created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_proposal_doc_status (doc_id, status)
) COMMENT '文档修改建议，人确认后才写入';
