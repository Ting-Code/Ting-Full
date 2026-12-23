-- Agent 对话菜单（浏览器渠道入口，对接独立进程 ting-claw）
INSERT INTO sys_menu (id, parent_id, type, name, path, component, icon, perm_code, sort, visible, status) VALUES
    (400, 0, 'M', 'Agent对话', '/agent/chat', 'agent/chat', 'CommentOutlined', 'agent:chat:use', 3, 1, 1);

INSERT INTO sys_role_menu (role_id, menu_id)
SELECT 1, m.id FROM sys_menu m
WHERE m.id = 400
  AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id = 1 AND rm.menu_id = m.id);
