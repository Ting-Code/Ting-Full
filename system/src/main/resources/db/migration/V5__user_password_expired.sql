ALTER TABLE sys_user
    ADD COLUMN password_expired TINYINT NOT NULL DEFAULT 0 COMMENT '1 需强制修改密码（新建/重置后）' AFTER password_hash;
