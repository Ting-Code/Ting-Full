import { http } from '../http';
import type { PageResult } from '../types';

/** 1 启用 0 停用 */
export type Status = 0 | 1;

export interface PageParams {
  pageNum: number;
  pageSize: number;
}

// ---------- 部门 ----------

export interface DeptNode {
  id: string;
  parentId: string;
  name: string;
  sort: number;
  leader: string | null;
  phone: string | null;
  status: Status;
  createdAt: string;
  /** 数据范围外的祖先节点，仅占位不可选 */
  disabled?: boolean;
  children: DeptNode[];
}

export interface DeptSaveRequest {
  parentId: string;
  name: string;
  sort: number;
  leader?: string;
  phone?: string;
  status: Status;
}

export const deptApi = {
  tree: (params?: { name?: string; status?: Status; scoped?: boolean }) =>
    http.get<DeptNode[]>('/system/depts/tree', params),
  create: (body: DeptSaveRequest) => http.post<string>('/system/depts', body),
  update: (id: string, body: DeptSaveRequest) => http.put<void>(`/system/depts/${id}`, body),
  remove: (id: string) => http.delete<void>(`/system/depts/${id}`),
};

// ---------- 菜单 ----------

export interface MenuView {
  id: string;
  parentId: string;
  type: 'D' | 'M' | 'B';
  name: string;
  path: string | null;
  component: string | null;
  icon: string | null;
  permCode: string | null;
  sort: number;
  visible: Status;
  status: Status;
  children: MenuView[];
}

export interface MenuSaveRequest {
  parentId: string;
  type: 'D' | 'M' | 'B';
  name: string;
  path?: string;
  component?: string;
  icon?: string;
  permCode?: string;
  sort: number;
  visible: Status;
  status: Status;
}

export const menuApi = {
  tree: () => http.get<MenuView[]>('/system/menus/tree'),
  create: (body: MenuSaveRequest) => http.post<string>('/system/menus', body),
  update: (id: string, body: MenuSaveRequest) => http.put<void>(`/system/menus/${id}`, body),
  remove: (id: string) => http.delete<void>(`/system/menus/${id}`),
};

// ---------- 角色 ----------

/** 1 全部 2 自定义部门 3 本部门 4 本部门及下级 5 仅本人 */
export type DataScope = 1 | 2 | 3 | 4 | 5;

export interface RoleView {
  id: string;
  code: string;
  name: string;
  dataScope: DataScope;
  sort: number;
  status: Status;
  remark: string | null;
  createdAt: string;
}

export interface RoleDetail extends Omit<RoleView, 'createdAt'> {
  menuIds: string[];
  deptIds: string[];
}

export interface RoleSaveRequest {
  code: string;
  name: string;
  dataScope: DataScope;
  sort: number;
  status: Status;
  remark?: string;
  menuIds: string[];
  deptIds: string[];
}

export interface RoleOption {
  id: string;
  code: string;
  name: string;
}

export const roleApi = {
  page: (params: PageParams & { keyword?: string; status?: Status }) =>
    http.get<PageResult<RoleView>>('/system/roles/page', params),
  options: () => http.get<RoleOption[]>('/system/roles/options'),
  detail: (id: string) => http.get<RoleDetail>(`/system/roles/${id}`),
  create: (body: RoleSaveRequest) => http.post<string>('/system/roles', body),
  update: (id: string, body: RoleSaveRequest) => http.put<void>(`/system/roles/${id}`, body),
  remove: (id: string) => http.delete<void>(`/system/roles/${id}`),
};

// ---------- 用户 ----------

export interface UserView {
  id: string;
  username: string;
  nickname: string;
  email: string | null;
  phone: string | null;
  deptId: string | null;
  deptName: string | null;
  status: Status;
  superAdmin: boolean;
  roleNames: string[];
  lastLoginAt: string | null;
  createdAt: string;
}

export interface UserDetail {
  id: string;
  username: string;
  nickname: string;
  email: string | null;
  phone: string | null;
  deptId: string | null;
  status: Status;
  superAdmin: boolean;
  remark: string | null;
  roleIds: string[];
}

export interface UserUpdateRequest {
  nickname: string;
  email?: string;
  phone?: string;
  deptId?: string;
  status: Status;
  roleIds: string[];
  remark?: string;
}

export interface UserCreateRequest extends UserUpdateRequest {
  username: string;
  password: string;
}

export const userApi = {
  page: (params: PageParams & { keyword?: string; status?: Status; deptId?: string }) =>
    http.get<PageResult<UserView>>('/system/users/page', params),
  detail: (id: string) => http.get<UserDetail>(`/system/users/${id}`),
  create: (body: UserCreateRequest) => http.post<string>('/system/users', body),
  update: (id: string, body: UserUpdateRequest) => http.put<void>(`/system/users/${id}`, body),
  resetPassword: (id: string, password: string) =>
    http.put<void>(`/system/users/${id}/password`, { password }),
  remove: (id: string) => http.delete<void>(`/system/users/${id}`),
};
