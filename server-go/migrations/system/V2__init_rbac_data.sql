INSERT INTO sys_dept (id, parent_id, ancestors, name, sort) VALUES
    (1, 0, '0', '总公司', 0),
    (2, 1, '0,1', '研发部', 1),
    (3, 1, '0,1', '运营部', 2);

-- 初始管理员 admin / admin123，首次登录后请修改密码
INSERT INTO sys_user (id, dept_id, username, nickname, email, password_hash, status, super_admin) VALUES
    (1, 1, 'admin', '超级管理员', NULL,
     '{bcrypt}$2b$10$NhoDqWn1A6VBdcb7Hr6RFOiY4/SkkrZbUp6EtKgkoKeNczJiyIqni', 1, 1);

INSERT INTO sys_role (id, code, name, data_scope, sort, remark) VALUES
    (1, 'admin', '管理员', 1, 1, '全部数据'),
    (2, 'staff', '普通员工', 5, 2, '只看自己的数据');

INSERT INTO sys_user_role (user_id, role_id) VALUES (1, 1);

INSERT INTO sys_menu (id, parent_id, type, name, path, component, icon, perm_code, sort) VALUES
    (100, 0,   'D', '系统管理', '/system', NULL, 'SettingOutlined', NULL, 1),
    (101, 100, 'M', '用户管理', '/system/user', 'system/user', 'UserOutlined', 'system:user:list', 1),
    (102, 100, 'M', '角色管理', '/system/role', 'system/role', 'TeamOutlined', 'system:role:list', 2),
    (103, 100, 'M', '菜单管理', '/system/menu', 'system/menu', 'MenuOutlined', 'system:menu:list', 3),
    (104, 100, 'M', '部门管理', '/system/dept', 'system/dept', 'ApartmentOutlined', 'system:dept:list', 4),
    (200, 0,   'D', '系统监控', '/monitor', NULL, 'DashboardOutlined', NULL, 2),
    (201, 200, 'M', '在线用户', '/monitor/online', 'monitor/online', 'WifiOutlined', 'monitor:online:list', 1),
    (202, 200, 'M', '登录日志', '/monitor/login-log', 'monitor/login-log', 'LoginOutlined', 'monitor:login-log:list', 2),
    (203, 200, 'M', '操作日志', '/monitor/oper-log', 'monitor/oper-log', 'FileTextOutlined', 'monitor:oper-log:list', 3);

INSERT INTO sys_menu (id, parent_id, type, name, perm_code, sort) VALUES
    (1011, 101, 'B', '查询用户', 'system:user:query', 1),
    (1012, 101, 'B', '新增用户', 'system:user:create', 2),
    (1013, 101, 'B', '修改用户', 'system:user:update', 3),
    (1014, 101, 'B', '删除用户', 'system:user:delete', 4),
    (1015, 101, 'B', '重置密码', 'system:user:reset-password', 5),
    (1021, 102, 'B', '查询角色', 'system:role:query', 1),
    (1022, 102, 'B', '新增角色', 'system:role:create', 2),
    (1023, 102, 'B', '修改角色', 'system:role:update', 3),
    (1024, 102, 'B', '删除角色', 'system:role:delete', 4),
    (1031, 103, 'B', '新增菜单', 'system:menu:create', 1),
    (1032, 103, 'B', '修改菜单', 'system:menu:update', 2),
    (1033, 103, 'B', '删除菜单', 'system:menu:delete', 3),
    (1041, 104, 'B', '新增部门', 'system:dept:create', 1),
    (1042, 104, 'B', '修改部门', 'system:dept:update', 2),
    (1043, 104, 'B', '删除部门', 'system:dept:delete', 3),
    (2011, 201, 'B', '强制下线', 'monitor:online:kick', 1);

-- 管理员角色拥有全部菜单；超级管理员本身也不依赖这些关联
INSERT INTO sys_role_menu (role_id, menu_id) SELECT 1, id FROM sys_menu;
