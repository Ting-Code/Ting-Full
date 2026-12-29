import axios, { AxiosError, type AxiosRequestConfig } from 'axios';
import type { R } from './types';

/** 接口失败统一抛这个错误，页面直接用 message 提示 */
export class ApiError extends Error {
  readonly code: number;
  readonly status: number;
  readonly traceId?: string;

  constructor(code: number, message: string, status: number, traceId?: string) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.traceId = traceId;
  }
}

let unauthorizedHandler: (() => void) | undefined;

/** 非 axios 的请求（如流式对话）遇到 401 时调用，与 axios 拦截器行为一致 */
export function notifyUnauthorized() {
  unauthorizedHandler?.();
}

/** 应用启动时注册：任何接口返回 401 都会调用（通常是跳登录页） */
export function onUnauthorized(handler: () => void) {
  unauthorizedHandler = handler;
}

/**
 * 同源请求，Cookie 自动带上。
 * axios 默认读 XSRF-TOKEN Cookie 写进 X-XSRF-TOKEN 头，正好对上 Spring Security 的 CSRF 约定。
 */
const instance = axios.create({
  baseURL: '/api',
  timeout: 15000,
  withCredentials: true,
});

instance.interceptors.response.use(
  (response) => response,
  (error: AxiosError<R<unknown>>) => {
    const status = error.response?.status ?? 0;
    const body = error.response?.data;
    if (status === 401) {
      unauthorizedHandler?.();
    }
    const message =
      body?.msg ?? (status === 0 ? '网络异常，请检查网络或稍后再试' : `请求失败（${status}）`);
    return Promise.reject(new ApiError(body?.code ?? status, message, status, body?.traceId));
  },
);

async function request<T>(config: AxiosRequestConfig): Promise<T> {
  const response = await instance.request<R<T>>(config);
  const body = response.data;
  if (body.code !== 0) {
    throw new ApiError(body.code, body.msg, response.status, body.traceId);
  }
  return body.data;
}

export const http = {
  get: <T>(url: string, params?: object, config?: AxiosRequestConfig) =>
    request<T>({ method: 'GET', url, params, ...config }),
  post: <T>(url: string, data?: unknown, config?: AxiosRequestConfig) =>
    request<T>({ method: 'POST', url, data, ...config }),
  put: <T>(url: string, data?: unknown, config?: AxiosRequestConfig) =>
    request<T>({ method: 'PUT', url, data, ...config }),
  delete: <T>(url: string, params?: object, config?: AxiosRequestConfig) =>
    request<T>({ method: 'DELETE', url, params, ...config }),
};
