import {
  LaptopOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { authApi, type MenuNode } from '@app/shared';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { App, Avatar, Button, Dropdown, Layout, Menu, Spin, theme, type MenuProps } from 'antd';
import { Suspense, useMemo } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router';
import { useMe } from '../auth/useMe';
import { useLayoutStore } from '../stores/layout';
import ThemeSwitch from '../theme/ThemeSwitch';
import { menuIcon } from './icons';

type MenuItem = Required<MenuProps>['items'][number];

function toMenuItems(nodes: MenuNode[]): MenuItem[] {
  return nodes
    .filter((node) => node.visible)
    .map((node) => {
      const key = node.path ?? node.id;
      if (node.type === 'D') {
        return {
          key,
          icon: menuIcon(node.icon),
          label: node.name,
          children: toMenuItems(node.children),
        };
      }
      return { key, icon: menuIcon(node.icon), label: node.name };
    });
}

/** 当前路径的所有上级目录，用来默认展开侧边栏 */
function ancestorKeys(nodes: MenuNode[], pathname: string, trail: string[] = []): string[] {
  for (const node of nodes) {
    if (node.path === pathname) {
      return trail;
    }
    const found = ancestorKeys(node.children, pathname, [...trail, node.path ?? node.id]);
    if (found.length) {
      return found;
    }
  }
  return [];
}

export default function BasicLayout() {
  const { data: me } = useMe();
  const { collapsed, toggle } = useLayoutStore();
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { message } = App.useApp();
  const { token } = theme.useToken();

  const menus = useMemo(() => me?.menus ?? [], [me]);
  const items = useMemo<MenuItem[]>(
    () => [{ key: '/', icon: menuIcon('HomeOutlined'), label: '首页' }, ...toMenuItems(menus)],
    [menus],
  );
  const defaultOpenKeys = useMemo(
    () => ancestorKeys(menus, location.pathname),
    // 只在首次渲染时计算展开项，之后由用户自己控制
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [menus],
  );

  const logout = useMutation({
    mutationFn: authApi.logout,
    onSettled: () => {
      queryClient.clear();
      navigate('/login', { replace: true });
    },
    onSuccess: () => message.success('已退出登录'),
  });

  const forcePassword = !!me?.user.passwordExpired;
  const userMenu: MenuProps['items'] = [
    {
      key: 'account',
      icon: <UserOutlined />,
      label: '个人中心',
      onClick: () => navigate('/account'),
    },
    {
      key: 'device',
      icon: <LaptopOutlined />,
      label: '设备授权',
      disabled: forcePassword,
      onClick: () => navigate('/device'),
    },
    { type: 'divider' },
    { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', onClick: () => logout.mutate() },
  ];

  return (
    <Layout style={{ minHeight: '100%' }}>
      {/* 侧边栏用 antd 的浅色主题：底色取容器色 --ant-color-bg-container，菜单文字取 --ant-color-text，
          随全局浅色 / 暗色算法自动切换；暗色主题的侧边栏是写死的深蓝底，不跟随外观 */}
      <Layout.Sider
        collapsible
        collapsed={collapsed}
        trigger={null}
        width={220}
        theme="light"
        style={{ borderInlineEnd: `1px solid ${token.colorBorderSecondary}` }}
      >
        <div
          style={{
            height: 56,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            color: token.colorText,
            fontSize: collapsed ? 16 : 18,
            fontWeight: 600,
            whiteSpace: 'nowrap',
          }}
        >
          {collapsed ? '后台' : '企业管理后台'}
        </div>
        <Menu
          mode="inline"
          style={{ borderInlineEnd: 'none' }}
          items={items}
          selectedKeys={[forcePassword ? '/account' : location.pathname]}
          defaultOpenKeys={defaultOpenKeys}
          onClick={({ key }) => navigate(forcePassword ? '/account' : key)}
        />
      </Layout.Sider>
      <Layout>
        <Layout.Header
          style={{
            padding: '0 16px',
            background: token.colorBgContainer,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            borderBottom: `1px solid ${token.colorBorderSecondary}`,
          }}
        >
          <Button
            type="text"
            icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
            onClick={toggle}
          />
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <ThemeSwitch />
            <Dropdown menu={{ items: userMenu }} placement="bottomRight" trigger={['click']}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer' }}>
                <Avatar style={{ background: token.colorPrimary }}>
                  {me?.user.nickname.slice(0, 1)}
                </Avatar>
                <span>{me?.user.nickname}</span>
              </div>
            </Dropdown>
          </div>
        </Layout.Header>
        <Layout.Content style={{ margin: 16 }}>
          <Suspense fallback={<Spin style={{ display: 'block', marginTop: 80 }} />}>
            <Outlet />
          </Suspense>
        </Layout.Content>
      </Layout>
    </Layout>
  );
}
