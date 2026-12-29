import { ApiError, http, notifyUnauthorized } from '../http';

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

export type AgentStreamHandlers = {
  /** 模型新生成的一段回答文字 */
  onDelta?: (text: string) => void;
  /** 已显示的增量作废（例如这一轮其实是工具调用，或最终回复被改写） */
  onReset?: () => void;
};

function readCookie(name: string): string {
  if (typeof document === 'undefined') {
    return '';
  }
  for (const part of document.cookie.split(';')) {
    const [k, ...rest] = part.trim().split('=');
    if (k === name) {
      return decodeURIComponent(rest.join('='));
    }
  }
  return '';
}

/**
 * 流式对话：POST /api/agent/chat/stream，按 Server-Sent Events 逐段接收回答。
 * 返回最终回复；停止按钮通过 signal 中断请求，服务端会随之取消这一轮。
 */
async function chatStream(
  text: string,
  images: string[] | undefined,
  files: AgentChatFile[] | undefined,
  opts: { signal?: AbortSignal } | undefined,
  handlers: AgentStreamHandlers,
): Promise<AgentChatResult> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    Accept: 'text/event-stream',
  };
  const csrf = readCookie('XSRF-TOKEN');
  if (csrf) {
    headers['X-XSRF-TOKEN'] = csrf;
  }
  const timeout = AbortSignal.timeout(180_000);
  const signal = opts?.signal ? AbortSignal.any([opts.signal, timeout]) : timeout;
  let response: Response;
  try {
    response = await fetch('/api/agent/chat/stream', {
      method: 'POST',
      credentials: 'include',
      headers,
      signal,
      body: JSON.stringify({
        text,
        ...(images && images.length > 0 ? { images } : {}),
        ...(files && files.length > 0 ? { files } : {}),
      }),
    });
  } catch (error) {
    if (opts?.signal?.aborted) {
      throw error;
    }
    throw new ApiError(0, '网络异常，请检查网络或稍后再试', 0);
  }
  const ct = response.headers.get('content-type') ?? '';
  if (response.status === 401) {
    notifyUnauthorized();
  }
  if (!response.ok || !ct.includes('text/event-stream') || !response.body) {
    let msg = response.ok ? '个人助理响应格式异常' : `请求失败（${response.status}）`;
    try {
      const body = (await response.json()) as { msg?: string };
      if (body.msg) msg = body.msg;
    } catch {
      /* ignore */
    }
    throw new ApiError(response.status, msg, response.status);
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buf = '';
  let result: AgentChatResult | null = null;
  let streamError = '';
  const handleBlock = (block: string) => {
    let event = 'message';
    const dataLines: string[] = [];
    for (const line of block.split('\n')) {
      if (line.startsWith('event:')) {
        event = line.slice(6).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).replace(/^ /, ''));
      }
    }
    if (dataLines.length === 0) {
      return;
    }
    let data: { text?: string; reply?: string; needs_confirm?: boolean; needsConfirm?: boolean; error?: string };
    try {
      data = JSON.parse(dataLines.join('\n'));
    } catch {
      return;
    }
    if (event === 'delta') {
      if (data.text) handlers.onDelta?.(data.text);
    } else if (event === 'reset') {
      handlers.onReset?.();
    } else if (event === 'done') {
      result = {
        reply: data.reply ?? '',
        needsConfirm: !!(data.needsConfirm ?? data.needs_confirm),
      };
    } else if (event === 'error') {
      streamError = data.error === 'timeout' ? '个人助理处理超时，请稍后再试' : data.error || '个人助理响应中断，请稍后再试';
    }
  };
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += decoder.decode(value, { stream: true });
      buf = buf.replace(/\r\n/g, '\n');
      let idx = buf.indexOf('\n\n');
      while (idx >= 0) {
        handleBlock(buf.slice(0, idx));
        buf = buf.slice(idx + 2);
        idx = buf.indexOf('\n\n');
      }
    }
  } catch (error) {
    if (opts?.signal?.aborted) {
      throw error;
    }
    throw new ApiError(0, '连接中断，请稍后再试', 0);
  }
  buf += decoder.decode();
  if (buf.trim()) {
    handleBlock(buf.replace(/\r\n/g, '\n'));
  }
  if (result) {
    return result;
  }
  throw new ApiError(0, streamError || '回复中断，请稍后再试', 0);
}

export const agentApi = {
  chatStream,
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
