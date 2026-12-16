-- 部门
CREATE TABLE sys_dept (
    id          BIGINT       NOT NULL COMMENT '主键',
    parent_id   BIGINT       NOT NULL DEFAULT 0 COMMENT '上级部门，0 表示顶级',
    ancestors   VARCHAR(500) NOT NULL DEFAULT '' COMMENT '祖先部门编号，逗号分隔，查下级用 FIND_IN_SET 或前缀匹配',
    name        VARCHAR(64)  NOT NULL COMMENT '部门名称',
    sort        INT          NOT NULL DEFAULT 0 COMMENT '同级排序，越小越靠前',
    leader      VARCHAR(64)  NULL COMMENT '负责人',
    phone       VARCHAR(32)  NULL COMMENT '联系电话',
    status      TINYINT      NOT NULL DEFAULT 1 COMMENT '1 启用 0 停用',
    created_by  BIGINT       NULL,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by  BIGINT       NULL,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted     TINYINT      NOT NULL DEFAULT 0 COMMENT '逻辑删除',
    PRIMARY KEY (id),
    KEY idx_parent (parent_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '部门';

-- 用户
CREATE TABLE sys_user (
    id             BIGINT       NOT NULL COMMENT '主键',
    dept_id        BIGINT       NULL COMMENT '所属部门',
    username       VARCHAR(64)  NOT NULL COMMENT '登录名',
    nickname       VARCHAR(64)  NOT NULL COMMENT '显示名',
    email          VARCHAR(128) NULL COMMENT '邮箱，可用于验证码登录',
    phone          VARCHAR(32)  NULL COMMENT '手机号',
    password_hash  VARCHAR(100) NOT NULL COMMENT '带算法前缀的密码哈希，如 {bcrypt}...',
    avatar         VARCHAR(255) NULL,
    status         TINYINT      NOT NULL DEFAULT 1 COMMENT '1 正常 0 停用',
    super_admin    TINYINT      NOT NULL DEFAULT 0 COMMENT '1 超级管理员，跳过权限码检查',
    last_login_ip  VARCHAR(64)  NULL,
    last_login_at  DATETIME     NULL,
    remark         VARCHAR(255) NULL,
    created_by     BIGINT       NULL,
    created_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by     BIGINT       NULL,
    updated_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted        TINYINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    UNIQUE KEY uk_username (username),
    UNIQUE KEY uk_email (email),
    KEY idx_dept (dept_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '用户';

-- 角色
CREATE TABLE sys_role (
    id          BIGINT       NOT NULL,
    code        VARCHAR(64)  NOT NULL COMMENT '角色编码，如 admin',
    name        VARCHAR(64)  NOT NULL,
    data_scope  TINYINT      NOT NULL DEFAULT 5 COMMENT '数据范围：1 全部 2 自定义部门 3 本部门 4 本部门及下级 5 仅本人',
    sort        INT          NOT NULL DEFAULT 0,
    status      TINYINT      NOT NULL DEFAULT 1 COMMENT '1 启用 0 停用',
    remark      VARCHAR(255) NULL,
    created_by  BIGINT       NULL,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by  BIGINT       NULL,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted     TINYINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    UNIQUE KEY uk_code (code)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '角色';

-- 菜单：目录、页面、按钮三类，按钮只承载权限码
CREATE TABLE sys_menu (
    id          BIGINT       NOT NULL,
    parent_id   BIGINT       NOT NULL DEFAULT 0,
    type        CHAR(1)      NOT NULL COMMENT 'D 目录 M 菜单页面 B 按钮',
    name        VARCHAR(64)  NOT NULL,
    path        VARCHAR(200) NULL COMMENT '前端路由',
    component   VARCHAR(200) NULL COMMENT '前端页面组件标识',
    icon        VARCHAR(64)  NULL,
    perm_code   VARCHAR(128) NULL COMMENT '权限码，如 system:user:create',
    sort        INT          NOT NULL DEFAULT 0,
    visible     TINYINT      NOT NULL DEFAULT 1 COMMENT '1 在侧边栏显示 0 隐藏',
    status      TINYINT      NOT NULL DEFAULT 1,
    created_by  BIGINT       NULL,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by  BIGINT       NULL,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted     TINYINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    KEY idx_parent (parent_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '菜单与按钮权限';

CREATE TABLE sys_user_role (
    user_id BIGINT NOT NULL,
    role_id BIGINT NOT NULL,
    PRIMARY KEY (user_id, role_id),
    KEY idx_role (role_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '用户-角色';

CREATE TABLE sys_role_menu (
    role_id BIGINT NOT NULL,
    menu_id BIGINT NOT NULL,
    PRIMARY KEY (role_id, menu_id),
    KEY idx_menu (menu_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '角色-菜单';

CREATE TABLE sys_role_dept (
    role_id BIGINT NOT NULL,
    dept_id BIGINT NOT NULL,
    PRIMARY KEY (role_id, dept_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '角色自定义数据范围';
