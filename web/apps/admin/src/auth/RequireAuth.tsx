import { Spin } from 'antd';
import { Navigate, Outlet, useLocation } from 'react-router';
import { useMe } from './useMe';

/** 拿不到当前用户就去登录页；需强制改密时只能进个人中心 */
export default function RequireAuth() {
  const location = useLocation();
  const { data, isPending, isError } = useMe();

  if (isPending) {
    return (
      <div style={{ height: '100%', display: 'grid', placeItems: 'center' }}>
        <Spin size="large" />
      </div>
    );
  }
  if (isError) {
    const redirect = encodeURIComponent(location.pathname + location.search);
    return <Navigate to={`/login?redirect=${redirect}`} replace />;
  }
  if (data?.user.passwordExpired && location.pathname !== '/account') {
    return <Navigate to="/account" replace />;
  }
  return <Outlet />;
}
