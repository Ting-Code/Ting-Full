import { CommentOutlined, SendOutlined } from '@ant-design/icons';
import { agentApi, type AgentChatResult } from '@app/shared';
import { App, Button, Card, Input, Space, Typography } from 'antd';
import { useEffect, useRef, useState } from 'react';
import { MarkdownView } from './MarkdownView';

type ChatItem = {
  id: string;
  role: 'user' | 'assistant';
  text: string;
  needsConfirm?: boolean;
};

export default function AgentChatPage() {
  const { message } = App.useApp();
  const [items, setItems] = useState<ChatItem[]>([]);
  const [text, setText] = useState('');
  const [sending, setSending] = useState(false);
  const [pendingConfirm, setPendingConfirm] = useState(false);
  const [loadingHistory, setLoadingHistory] = useState(true);
  const bottomRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [items, sending]);

  // 打开页面时读回当前用户网页会话的最近对话，并恢复等待确认的按钮。
  useEffect(() => {
    let cancelled = false;
    agentApi
      .history()
      .then((res) => {
        if (cancelled) {
          return;
        }
        const restored: ChatItem[] = (res.messages ?? []).map((m, i) => ({
          id: `h-${i}`,
          role: m.role === 'user' ? 'user' : 'assistant',
          text: m.content,
        }));
        setItems((prev) => [...restored, ...prev]);
        if (res.needsConfirm) {
          setPendingConfirm(true);
        }
      })
      .catch((error: unknown) => {
        if (!cancelled) {
          message.error(error instanceof Error ? error.message : '读取历史对话失败');
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoadingHistory(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [message]);

  async function send(raw: string) {
    const content = raw.trim();
    if (!content || sending || loadingHistory) {
      return;
    }
    const userItem: ChatItem = { id: `u-${Date.now()}`, role: 'user', text: content };
    setItems((prev) => [...prev, userItem]);
    setText('');
    setSending(true);
    setPendingConfirm(false);
    try {
      const res: AgentChatResult = await agentApi.chat(content);
      setItems((prev) => [
        ...prev,
        {
          id: `a-${Date.now()}`,
          role: 'assistant',
          text: res.reply || '（没有返回文字）',
          needsConfirm: res.needsConfirm,
        },
      ]);
      setPendingConfirm(!!res.needsConfirm);
    } catch (error) {
      const msg = error instanceof Error ? error.message : '发送失败';
      message.error(msg);
      setItems((prev) => [
        ...prev,
        { id: `a-${Date.now()}`, role: 'assistant', text: `出错了：${msg}` },
      ]);
    } finally {
      setSending(false);
    }
  }

  return (
    <Card
      title={
        <Space>
          <CommentOutlined />
          <span>Agent对话</span>
        </Space>
      }
      extra={<Typography.Text type="secondary">对接个人云助理 Ting云bot</Typography.Text>}
      styles={{ body: { display: 'flex', flexDirection: 'column', height: 'calc(100vh - 180px)', minHeight: 420 } }}
    >
      <div style={{ flex: 1, overflow: 'auto', paddingRight: 8, marginBottom: 16 }}>
        {loadingHistory && <Typography.Text type="secondary">正在读取历史对话…</Typography.Text>}
        {!loadingHistory && items.length === 0 && (
          <Typography.Paragraph type="secondary">
            在这里和个人助理对话。写操作仍会先请你确认；确认后才会执行。
          </Typography.Paragraph>
        )}
        {items.map((item) => (
          <div
            key={item.id}
            style={{
              display: 'flex',
              justifyContent: item.role === 'user' ? 'flex-end' : 'flex-start',
              marginBottom: 12,
            }}
          >
            <div
              style={{
                maxWidth: '78%',
                whiteSpace: item.role === 'user' ? 'pre-wrap' : 'normal',
                wordBreak: 'break-word',
                padding: '10px 14px',
                borderRadius: 10,
                background: item.role === 'user' ? '#1677ff' : '#f5f5f5',
                color: item.role === 'user' ? '#fff' : 'rgba(0,0,0,0.88)',
              }}
            >
              {item.role === 'assistant' ? <MarkdownView text={item.text} /> : item.text}
            </div>
          </div>
        ))}
        {sending && (
          <Typography.Text type="secondary">助理处理中…</Typography.Text>
        )}
        <div ref={bottomRef} />
      </div>

      {pendingConfirm && (
        <Space style={{ marginBottom: 12 }}>
          <Button type="primary" disabled={sending} onClick={() => send('确认')}>
            确认执行
          </Button>
          <Button danger disabled={sending} onClick={() => send('取消')}>
            取消
          </Button>
          <Typography.Text type="secondary">也可以直接在下方输入「确认」或「取消」</Typography.Text>
        </Space>
      )}

      <Space.Compact style={{ width: '100%' }}>
        <Input.TextArea
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder="输入消息，Enter 发送，Shift+Enter 换行"
          autoSize={{ minRows: 2, maxRows: 6 }}
          disabled={sending || loadingHistory}
          onPressEnter={(e) => {
            if (!e.shiftKey) {
              e.preventDefault();
              void send(text);
            }
          }}
        />
        <Button
          type="primary"
          icon={<SendOutlined />}
          loading={sending}
          disabled={loadingHistory}
          onClick={() => void send(text)}
          style={{ height: 'auto' }}
        >
          发送
        </Button>
      </Space.Compact>
    </Card>
  );
}
