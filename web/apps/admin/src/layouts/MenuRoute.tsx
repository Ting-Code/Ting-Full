import type { MenuNode } from '@app/shared';
import { Button, Result } from 'antd';
import { lazy, useMemo, type ComponentType, type LazyExoticComponent } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useMe } from '../auth/useMe';

/** 菜单的 component 字段（如 system/user）对应 src/pages/system/user/index.tsx */
/** 登录页和首页是固定路由，已在 router.tsx 里静态引入，不参与按菜单懒加载 */
const pageModules = import.meta.glob<{ default: ComponentType }>([
  '../pages/**/index.tsx',
  '!../pages/login/index.tsx',
  '!../pages/dashboard/index.tsx',
  '!../pages/account/index.tsx',
  '!../pages/device/index.tsx',
]);
const lazyPages = new Map<string, LazyExoticComponent<ComponentType>>();

function loadPage(component: string) {
  const key = `../pages/${component}/index.tsx`;
  const loader = pageModules[key];
  if (!loader) {
    return null;
  }
  if (!lazyPages.has(key)) {
    lazyPages.set(key, lazy(loader));
  }
  return lazyPages.get(key)!;
}

function findMenu(nodes: MenuNode[], pathname: string): MenuNode | undefined {
  for (const node of nodes) {
    if (node.type === 'M' && node.path === pathname) {
      return node;
    }
    const found = findMenu(node.children, pathname);
    if (found) {
      return found;
    }
  }
  return undefined;
}

/**
 * 按后端菜单渲染页面：菜单里没有的路径一律 404，用户看不到没授权的页面。
 */
export default function MenuRoute() {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const { data: me } = useMe();
  const menu = useMemo(() => findMenu(me?.menus ?? [], pathname), [me, pathname]);

  if (!menu) {
    return (
      <Result
        status="404"
        title="页面不存在"
        subTitle="地址不对，或者你没有这个页面的权限。"
        extra={<Button onClick={() => navigate('/')}>回首页</Button>}
      />
    );
  }
  const Page = menu.component ? loadPage(menu.component) : null;
  if (!Page) {
    return <Result status="info" title={menu.name} subTitle="页面开发中，下一步实现。" />;
  }
  return <Page />;
}
