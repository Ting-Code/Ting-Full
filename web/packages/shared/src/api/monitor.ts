import { http } from '../http';
import type { PageResult } from '../types';
import type { PageParams } from './system';

// ---------- 在线用户 ----------

export interface OnlineSession {
  /** Token 的哈希，用来强制下线 */
  id: string;
  userId: string;
  username: string;
  nickname: string | null;
  deptName: string | null;
  client: 'WEB' | 'CLI';
  ip: string;
  userAgent: string;
  loginAt: string;
  lastAccessAt: string;
  /** 最长有效期截止时间 */
  expireAt: string;
  /** 是否是自己当前这次登录 */
  current: boolean;
}

export interface OnlineQuery extends PageParams {
  username?: string;
  ip?: string;
}

export const onlineApi = {
  page: (params: OnlineQuery) =>
    http.get<PageResult<OnlineSession>>('/system/online/page', params),
  kick: (id: string) => http.delete<void>(`/system/online/${id}`),
};

// ---------- 登录日志 ----------

export type LoginType = 'PASSWORD' | 'EMAIL';

export interface LoginLogView {
  id: string;
  userId: string | null;
  username: string;
  loginType: LoginType;
  client: 'WEB' | 'CLI';
  ip: string;
  userAgent: string;
  /** 1 成功 0 失败 */
  status: 0 | 1;
  msg: string;
  createdAt: string;
}

export interface LoginLogQuery extends PageParams {
  username?: string;
  ip?: string;
  status?: 0 | 1;
  loginType?: LoginType;
  /** YYYY-MM-DD，含当天 */
  beginDate?: string;
  endDate?: string;
}

export const loginLogApi = {
  page: (params: LoginLogQuery) =>
    http.get<PageResult<LoginLogView>>('/system/login-logs/page', params),
};

// ---------- 操作日志 ----------

export interface OperLogView {
  id: string;
  userId: string | null;
  username: string;
  module: string;
  action: string;
  requestMethod: string;
  requestUri: string;
  /** 处理方法，类名#方法名 */
  handler: string;
  ip: string;
  /** 只在详情里返回 */
  userAgent: string | null;
  /** 请求参数 JSON，敏感字段已打码；只在详情里返回 */
  params: string | null;
  /** 1 成功 0 失败 */
  status: 0 | 1;
  errorMsg: string;
  costMs: number;
  traceId: string;
  createdAt: string;
}

export interface OperLogQuery extends PageParams {
  username?: string;
  module?: string;
  action?: string;
  status?: 0 | 1;
  /** YYYY-MM-DD，含当天 */
  beginDate?: string;
  endDate?: string;
}

/** 与后端 @OperLog 的 module 保持一致，筛选下拉用 */
export const OPER_LOG_MODULES = [
  '用户管理',
  '角色管理',
  '菜单管理',
  '部门管理',
  '在线用户',
] as const;

export const operLogApi = {
  page: (params: OperLogQuery) =>
    http.get<PageResult<OperLogView>>('/system/oper-logs/page', params),
  detail: (id: string) => http.get<OperLogView>(`/system/oper-logs/${id}`),
};
