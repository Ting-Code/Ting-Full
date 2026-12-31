import { http } from '../http';
import type { PageResult } from '../types';

export interface DocSummary {
  id: string;
  title: string;
  slug: string;
  version: number;
  updatedAt: string;
  publicPath: string;
}

export interface DocView {
  id: string;
  ownerId: string;
  title: string;
  slug: string;
  body: string;
  version: number;
  createdAt: string;
  updatedAt: string;
  publicPath: string;
}

export interface DocCreateRequest {
  title: string;
}

export interface DocUpdateRequest {
  title: string;
  body: string;
  version: number;
}

export interface DocPublishRequest {
  title?: string;
  slug?: string;
  html: string;
}

export interface ProposalView {
  id: string;
  docId: string;
  proposerId: string;
  newBody: string;
  baseVersion: number;
  status: number;
  createdAt: string;
}

export interface DocProposeRequest {
  newBody: string;
  baseVersion: number;
}

/**
 * 保存、发布大页面时请求体可能有几 MB，默认 15 秒在慢网络下不够，
 * 单独放宽到 3 分钟，与服务器给文档接口的读取期限一致。
 */
const LARGE_BODY_TIMEOUT = 180_000;

export const docApi = {
  page: (params: { pageNum: number; pageSize: number }) =>
    http.get<PageResult<DocSummary>>('/doc/docs', params),
  get: (id: string) => http.get<DocView>(`/doc/docs/${id}`),
  create: (body: DocCreateRequest) => http.post<DocView>('/doc/docs', body),
  update: (id: string, body: DocUpdateRequest) => http.put<DocView>(`/doc/docs/${id}`, body, { timeout: LARGE_BODY_TIMEOUT }),
  publish: (body: DocPublishRequest) => http.post<DocView>('/doc/docs/publish', body, { timeout: LARGE_BODY_TIMEOUT }),
  remove: (id: string) => http.delete<void>(`/doc/docs/${id}`),
};

export const proposalApi = {
  listPending: (docId: string) => http.get<ProposalView[]>(`/doc/docs/${docId}/proposals`),
  propose: (docId: string, body: DocProposeRequest) =>
    http.post<ProposalView>(`/doc/docs/${docId}/proposals`, body, { timeout: LARGE_BODY_TIMEOUT }),
  accept: (id: string) => http.post<DocView>(`/doc/proposals/${id}/accept`),
};

/** 开发时 Vite 已代理 /p；生产与后台同域即可直接拼 origin。 */
export function publicPageUrl(publicPath: string): string {
  if (typeof window === 'undefined') {
    return publicPath;
  }
  return `${window.location.origin}${publicPath}`;
}
