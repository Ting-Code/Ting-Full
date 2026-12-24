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
};

export const agentApi = {
  chat: (text: string, images?: string[]) =>
    http.post<AgentChatResult>(
      '/agent/chat',
      images && images.length > 0 ? { text, images } : { text },
      { timeout: 180_000 },
    ),
  history: () => http.get<AgentHistoryResult>('/agent/chat'),
};
