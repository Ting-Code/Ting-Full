import type { ReactNode } from 'react';
import { usePermission } from './useMe';

/**
 * 按钮级权限：没有权限码就不渲染。只是体验优化，真正的拦截在后端 @PreAuthorize。
 */
export default function Auth({ code, children }: { code: string; children: ReactNode }) {
  const can = usePermission();
  return can(code) ? <>{children}</> : null;
}
