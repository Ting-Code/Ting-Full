/** 权限码常量，与后端 sys_menu.perm_code 一一对应 */
export const PERMS = {
  user: {
    list: 'system:user:list',
    query: 'system:user:query',
    create: 'system:user:create',
    update: 'system:user:update',
    delete: 'system:user:delete',
    resetPassword: 'system:user:reset-password',
  },
  role: {
    list: 'system:role:list',
    query: 'system:role:query',
    create: 'system:role:create',
    update: 'system:role:update',
    delete: 'system:role:delete',
  },
  menu: {
    list: 'system:menu:list',
    create: 'system:menu:create',
    update: 'system:menu:update',
    delete: 'system:menu:delete',
  },
  dept: {
    list: 'system:dept:list',
    create: 'system:dept:create',
    update: 'system:dept:update',
    delete: 'system:dept:delete',
  },
  online: {
    list: 'monitor:online:list',
    kick: 'monitor:online:kick',
  },
  loginLog: {
    list: 'monitor:login-log:list',
  },
  operLog: {
    list: 'monitor:oper-log:list',
  },
  doc: {
    list: 'doc:doc:list',
    create: 'doc:doc:create',
    update: 'doc:doc:update',
    delete: 'doc:doc:delete',
  },
  agent: {
    chat: 'agent:chat:use',
  },
} as const;

/** 超级管理员的权限码是 *，拥有全部权限 */
export function hasPermission(owned: readonly string[], code: string): boolean {
  return owned.includes('*') || owned.includes(code);
}