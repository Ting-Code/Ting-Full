import { authApi, hasPermission } from '@app/shared';
import { useQuery } from '@tanstack/react-query';

export const ME_QUERY_KEY = ['auth', 'me'] as const;

/** 当前用户、权限码、菜单树；登录后拉一次，缓存在 TanStack Query 里 */
export function useMe() {
  return useQuery({
    queryKey: ME_QUERY_KEY,
    queryFn: authApi.me,
    staleTime: 5 * 60 * 1000,
  });
}

export function usePermission() {
  const { data } = useMe();
  const owned = data?.permissions ?? [];
  return (code: string) => hasPermission(owned, code);
}
