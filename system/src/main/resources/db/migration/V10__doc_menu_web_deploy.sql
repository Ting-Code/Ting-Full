-- 文档入口不再使用二级菜单：顶层直接显示「网页部署」，打开原来的页面列表。
-- 原来的「我的文档」仍保留给权限和路由，只是不在侧栏显示。
UPDATE sys_menu
SET type = 'M',
    name = '网页部署',
    path = '/doc/mine',
    component = 'doc/mine'
WHERE id = 300;

UPDATE sys_menu
SET visible = 0
WHERE id = 301;
