-- 文档工作台菜单（R4/R5）；编辑页不进侧栏，仅供路由匹配
INSERT INTO sys_menu (id, parent_id, type, name, path, component, icon, perm_code, sort, visible, status) VALUES
    (300, 0,   'D', '文档工作台', '/doc', NULL, 'FileTextOutlined', NULL, 0, 1, 1),
    (301, 300, 'M', '我的文档', '/doc/mine', 'doc/mine', 'FileTextOutlined', 'doc:doc:list', 1, 1, 1),
    (302, 300, 'M', '编辑文档', '/doc/edit', 'doc/edit', NULL, 'doc:doc:update', 2, 0, 1);

INSERT INTO sys_menu (id, parent_id, type, name, perm_code, sort, visible, status) VALUES
    (3011, 301, 'B', '新建文档', 'doc:doc:create', 1, 1, 1),
    (3012, 301, 'B', '保存文档', 'doc:doc:update', 2, 1, 1);

INSERT INTO sys_role_menu (role_id, menu_id)
SELECT 1, m.id FROM sys_menu m
WHERE m.id IN (300, 301, 302, 3011, 3012)
  AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id = 1 AND rm.menu_id = m.id);
