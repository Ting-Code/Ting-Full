-- 登录日志：只增不改，不做逻辑删除
CREATE TABLE sys_login_log (
    id          BIGINT       NOT NULL COMMENT '主键',
    user_id     BIGINT       NULL COMMENT '登录成功或账号存在时才有',
    username    VARCHAR(128) NOT NULL COMMENT '用户输入的用户名或邮箱',
    login_type  VARCHAR(16)  NOT NULL COMMENT 'PASSWORD 账号密码 / EMAIL 邮箱验证码',
    client      VARCHAR(16)  NOT NULL COMMENT 'WEB / CLI',
    ip          VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent  VARCHAR(255) NOT NULL DEFAULT '',
    status      TINYINT      NOT NULL COMMENT '1 成功 0 失败',
    msg         VARCHAR(255) NOT NULL DEFAULT '' COMMENT '失败原因',
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_created_at (created_at),
    KEY idx_username (username)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '登录日志';
