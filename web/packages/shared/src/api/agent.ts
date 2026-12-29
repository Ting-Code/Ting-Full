import { http } from '../http';

export type AgentChatResult = {
  reply: string;
  needsConfirm: boolean;
};

export type AgentHistoryMessage = {
  role: 'user' | 'assistant';
  content: string;
};

export type AgentHistoryResult = {
  messages: AgentHistoryMessage[];
  needsConfirm: boolean;
  /** 更早对话的摘要，刷新后可回顾 */
  digest?: string;
};

export type AgentScheduleItem = {
  id: string;
  title: string;
  instruction: string;
  kind: 'once' | 'daily' | 'weekly' | string;
  /** 执行时间说明，例如「每天 08:00」「一次性 2026-12-24 17:31」 */
  when: string;
  /** 下次执行时间，YYYY-MM-DD HH:mm，Asia/Singapore */
  nextRun: string;
};

export type AgentSchedulesResult = {
  schedules: AgentScheduleItem[];
  timezone: string;
};

export type AgentSkillItem = {
  name: string;
  /** 一句用途说明 */
  summary: string;
  /** 保存的步骤全文（只读展示） */
  steps?: string;
};

export type AgentSkillsResult = {
  skills: AgentSkillItem[];
};

export type AgentChatFile = {
  name: string;
  /** data URL 或纯 base64 */
  data: string;
};

export const agentApi = {
  chat: (text: string, images?: string[], files?: AgentChatFile[], opts?: { signal?: AbortSignal }) =>
    http.post<AgentChatResult>(
      '/agent/chat',
      {
        text,
        ...(images && images.length > 0 ? { images } : {}),
        ...(files && files.length > 0 ? { files } : {}),
      },
      { timeout: 180_000, signal: opts?.signal },
    ),
  history: () => http.get<AgentHistoryResult>('/agent/chat'),
  schedules: () => http.get<AgentSchedulesResult>('/agent/schedules'),
  skills: () => http.get<AgentSkillsResult>('/agent/skills'),
  /** 下载助理交回的文件；需已登录且有 agent:chat:use。返回 blob 供页面保存。 */
  downloadFile: async (id: string): Promise<Blob> => {
    const response = await fetch(`/api/agent/chat/files/${encodeURIComponent(id)}`, {
      method: 'GET',
      credentials: 'include',
    });
    const ct = response.headers.get('content-type') ?? '';
    if (!response.ok || ct.includes('application/json')) {
      let msg = '下载失败';
      try {
        const body = (await response.json()) as { msg?: string };
        if (body.msg) msg = body.msg;
      } catch {
        /* ignore */
      }
      throw new Error(msg);
    }
    return response.blob();
  },
};
