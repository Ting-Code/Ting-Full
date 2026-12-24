import { onUnauthorized } from '@app/shared';
import { QueryClientProvider } from '@tanstack/react-query';
import { App as AntApp, ConfigProvider, theme as antdTheme } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { RouterProvider } from 'react-router';
import { queryClient } from './lib/queryClient';
import { router } from './router';
import { ANTD_CSS_VAR_KEY, useTheme } from './theme/theme';

onUnauthorized(() => {
  const { pathname, search } = window.location;
  if (pathname === '/login') {
    return;
  }
  queryClient.clear();
  router.navigate(`/login?redirect=${encodeURIComponent(pathname + search)}`, { replace: true });
});

export default function App() {
  const { theme } = useTheme();
  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        algorithm: theme === 'dark' ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
        // 固定 antd CSS 变量的 key，让 --ant-* 挂在 <html class="admin-theme"> 上，自定义样式也能直接引用
        cssVar: { key: ANTD_CSS_VAR_KEY },
        token: { colorPrimary: '#1677ff' },
      }}
    >
      <AntApp>
        <QueryClientProvider client={queryClient}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </AntApp>
    </ConfigProvider>
  );
}
