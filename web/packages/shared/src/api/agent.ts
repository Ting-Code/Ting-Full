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
  chat: (text: string, image?: string) =>
    http.post<AgentChatResult>('/agent/chat', image ? { text, image } : { text }, { timeout: 180_000 }),
  history: () => http.get<AgentHistoryResult>('/agent/chat'),
};
