import {
  LaptopOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { authApi, type MenuNode } from '@app/shared';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { App, Avatar, Button, Drawer, Dropdown, Layout, Menu, Spin, theme, type MenuProps } from 'antd';
import { Suspense, useEffect, useMemo, useState } from 'react';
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

/**
 * 窄屏（手机）判断只看视口宽度，用 CSS 媒体查询，不看 User-Agent：
 * 同一套布局按宽度切换，桌面端保持原样，手机端侧边栏改成抽屉。
 */
const NARROW_QUERY = '(max-width: 767px)';

function useNarrowScreen() {
  const [narrow, setNarrow] = useState(
    () => typeof window !== 'undefined' && window.matchMedia(NARROW_QUERY).matches,
  );
  useEffect(() => {
    const mq = window.matchMedia(NARROW_QUERY);
    const onChange = () => setNarrow(mq.matches);
    onChange();
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);
  return narrow;
}

export default function BasicLayout() {
  const narrow = useNarrowScreen();
  const [navOpen, setNavOpen] = useState(false);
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

  // 从手机宽度切回桌面宽度时，收起抽屉
  useEffect(() => {
    if (!narrow) {
      setNavOpen(false);
    }
  }, [narrow]);

  const forcePassword = !!me?.user.passwordExpired;

  const go = (key: string) => {
    navigate(forcePassword ? '/account' : key);
    setNavOpen(false);
  };

  const menu = (onNavigate: (key: string) => void) => (
    <Menu
      mode="inline"
      style={{ borderInlineEnd: 'none' }}
      items={items}
      selectedKeys={[forcePassword ? '/account' : location.pathname]}
      defaultOpenKeys={defaultOpenKeys}
      onClick={({ key }) => onNavigate(key)}
    />
  );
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
    <Layout className="admin-layout" style={{ minHeight: '100%' }}>
      {/* 侧边栏用 antd 的浅色主题：底色取容器色 --ant-color-bg-container，菜单文字取 --ant-color-text，
          随全局浅色 / 暗色算法自动切换；暗色主题的侧边栏是写死的深蓝底，不跟随外观 */}
      {/* 窄屏不渲染固定侧边栏，否则 220px 会挤掉大部分内容宽度；菜单放进下面的抽屉 */}
      {!narrow && (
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
        {menu((key) => navigate(forcePassword ? '/account' : key))}
      </Layout.Sider>
      )}
      {narrow && (
        <Drawer
          placement="left"
          open={navOpen}
          onClose={() => setNavOpen(false)}
          size="min(280px, calc(100vw - 56px))"
          title="企业管理后台"
          className="admin-nav-drawer"
          styles={{ body: { padding: '8px 0' } }}
        >
          {menu(go)}
        </Drawer>
      )}
      <Layout className="admin-main">
        <Layout.Header
          className="admin-header"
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
            className="admin-header-toggle"
            icon={narrow || collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
            onClick={narrow ? () => setNavOpen(true) : toggle}
            aria-label={narrow ? '打开菜单' : collapsed ? '展开侧边栏' : '收起侧边栏'}
          />
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <ThemeSwitch />
            <Dropdown menu={{ items: userMenu }} placement="bottomRight" trigger={['click']}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer' }}>
                <Avatar style={{ background: token.colorPrimary }}>
                  {me?.user.nickname.slice(0, 1)}
                </Avatar>
                <span className="admin-header-name">{me?.user.nickname}</span>
              </div>
            </Dropdown>
          </div>
        </Layout.Header>
        <Layout.Content className="admin-content" style={{ margin: 16 }}>
          <Suspense fallback={<Spin style={{ display: 'block', marginTop: 80 }} />}>
            <Outlet />
          </Suspense>
        </Layout.Content>
      </Layout>
    </Layout>
  );
}
