import { createBrowserRouter } from 'react-router';
import RequireAuth from './auth/RequireAuth';
import BasicLayout from './layouts/BasicLayout';
import MenuRoute from './layouts/MenuRoute';
import AccountPage from './pages/account';
import DeviceAuthorizePage from './pages/device';
import DashboardPage from './pages/dashboard';
import LoginPage from './pages/login';

/**
 * 只有登录页和首页是固定路由；其余页面由后端菜单决定，见 MenuRoute。
 */
export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  {
    element: <RequireAuth />,
    children: [
      {
        element: <BasicLayout />,
        children: [
          { index: true, element: <DashboardPage /> },
          { path: 'account', element: <AccountPage /> },
          { path: 'device', element: <DeviceAuthorizePage /> },
          { path: '*', element: <MenuRoute /> },
        ],
      },
    ],
  },
]);
