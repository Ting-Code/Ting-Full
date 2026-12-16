-- 操作日志：只记写操作（增删改、踢人等），查询不记
CREATE TABLE sys_oper_log (
    id             BIGINT        NOT NULL,
    user_id        BIGINT        NULL,
    username       VARCHAR(64)   NOT NULL DEFAULT '',
    module         VARCHAR(64)   NOT NULL COMMENT '业务模块，如 用户管理',
    action         VARCHAR(64)   NOT NULL COMMENT '操作，如 新增用户',
    request_method VARCHAR(10)   NOT NULL DEFAULT '',
    request_uri    VARCHAR(255)  NOT NULL DEFAULT '',
    handler        VARCHAR(200)  NOT NULL DEFAULT '' COMMENT '处理方法，类名#方法名',
    ip             VARCHAR(64)   NOT NULL DEFAULT '',
    user_agent     VARCHAR(255)  NOT NULL DEFAULT '',
    params         TEXT          NULL COMMENT '请求参数 JSON，敏感字段已打码',
    status         TINYINT       NOT NULL COMMENT '1 成功 0 失败',
    error_msg      VARCHAR(500)  NOT NULL DEFAULT '',
    cost_ms        INT           NOT NULL DEFAULT 0,
    trace_id       VARCHAR(64)   NOT NULL DEFAULT '',
    created_at     DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_created_at (created_at),
    KEY idx_username (username),
    KEY idx_module (module)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '操作日志';
