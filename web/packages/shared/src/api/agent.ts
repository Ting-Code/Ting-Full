import { http } from '../http';

export type AgentChatResult = {
  reply: string;
  needsConfirm: boolean;
};

export const agentApi = {
  chat: (text: string) =>
    http.post<AgentChatResult>('/agent/chat', { text }, { timeout: 180_000 }),
};
