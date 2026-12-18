-- 文档删除按钮权限（挂在「我的文档」下）
INSERT INTO sys_menu (id, parent_id, type, name, perm_code, sort, visible, status) VALUES
    (3013, 301, 'B', '删除文档', 'doc:doc:delete', 3, 1, 1);

INSERT INTO sys_role_menu (role_id, menu_id)
SELECT 1, m.id FROM sys_menu m
WHERE m.id = 3013
  AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id = 1 AND rm.menu_id = m.id);