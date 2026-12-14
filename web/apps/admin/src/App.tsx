import { onUnauthorized } from '@app/shared';
import { QueryClientProvider } from '@tanstack/react-query';
import { App as AntApp, ConfigProvider } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { RouterProvider } from 'react-router';
import { queryClient } from './lib/queryClient';
import { router } from './router';

onUnauthorized(() => {
  const { pathname, search } = window.location;
  if (pathname === '/login') {
    return;
  }
  queryClient.clear();
  router.navigate(`/login?redirect=${encodeURIComponent(pathname + search)}`, { replace: true });
});

export default function App() {
  return (
    <ConfigProvider locale={zhCN} theme={{ token: { colorPrimary: '#1677ff' } }}>
      <AntApp>
        <QueryClientProvider client={queryClient}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </AntApp>
    </ConfigProvider>
  );
}
