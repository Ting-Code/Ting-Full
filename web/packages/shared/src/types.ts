/** 后端统一返回体 */
export interface R<T> {
  code: number;
  msg: string;
  data: T;
  traceId?: string;
}

export interface PageResult<T> {
  records: T[];
  total: number;
  pageNum: number;
  pageSize: number;
}

export interface CaptchaResponse {
  captchaId: string;
  /** data URL，直接作为 img 的 src */
  image: string;
}

export interface LoginRequest {
  username: string;
  password: string;
  captchaId: string;
  captchaCode: string;
  client?: 'WEB' | 'CLI';
}

export interface EmailCodeRequest {
  email: string;
  captchaId: string;
  captchaCode: string;
}

export interface EmailLoginRequest {
  email: string;
  /** 6 位数字 */
  code: string;
  client?: 'WEB' | 'CLI';
}

export interface LoginResponse {
  /** 只有 CLI 登录才返回；网页的 Token 在 HttpOnly Cookie 里 */
  token?: string;
  expiresInSeconds: number;
}

export type MenuType = 'D' | 'M' | 'B';

export interface MenuNode {
  /** 雪花 ID 按字符串传输 */
  id: string;
  parentId: string;
  type: MenuType;
  name: string;
  path: string | null;
  component: string | null;
  icon: string | null;
  visible: boolean;
  children: MenuNode[];
}

export interface UserProfile {
  id: string;
  username: string;
  nickname: string;
  email: string | null;
  avatar: string | null;
  deptId: string | null;
  /** 需强制修改密码时为 true */
  passwordExpired: boolean;
}

export interface ProfileResponse {
  id: string;
  username: string;
  nickname: string;
  email: string | null;
  phone: string | null;
  avatar: string | null;
  deptId: string | null;
  passwordExpired: boolean;
}

export interface ProfileUpdateRequest {
  nickname: string;
  phone?: string;
}

export interface ChangePasswordRequest {
  oldPassword: string;
  newPassword: string;
}

export interface BindEmailRequest {
  email: string;
  code: string;
}

export interface DeviceAuthorizeRequest {
  userCode: string;
}

export interface MeResponse {
  user: UserProfile;
  roles: string[];
  /** 超级管理员为 ["*"] */
  permissions: string[];
  menus: MenuNode[];
}
