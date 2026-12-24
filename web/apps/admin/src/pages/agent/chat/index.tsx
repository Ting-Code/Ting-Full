import { PictureOutlined, SendOutlined } from '@ant-design/icons';
import { agentApi, type AgentChatResult } from '@app/shared';
import { App, Button, Input, Space, Typography } from 'antd';
import { useEffect, useRef, useState } from 'react';
import { MarkdownView } from './MarkdownView';

type ChatItem = {
  id: string;
  role: 'user' | 'assistant';
  text: string;
  images?: string[];
  needsConfirm?: boolean;
};

const imageTypes = new Set(['image/jpeg', 'image/png', 'image/gif', 'image/webp']);

function readImage(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    if (!imageTypes.has(file.type)) {
      reject(new Error('请选择 JPEG、PNG、GIF 或 WebP 图片'));
      return;
    }
    if (file.size > 8 * 1024 * 1024) {
      reject(new Error('图片太大，请换一张小一点的'));
      return;
    }
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.onerror = () => reject(new Error('读取图片失败'));
    reader.readAsDataURL(file);
  });
}


const maxPendingImages = 6;

export default function AgentChatPage() {
  const { message } = App.useApp();
  const [items, setItems] = useState<ChatItem[]>([]);
  const [text, setText] = useState('');
  const [images, setImages] = useState<string[]>([]);
  const fileRef = useRef<HTMLInputElement>(null);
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


  async function addImages(files: File[]) {
    const loaded: string[] = [];
    for (const file of files) {
      try {
        loaded.push(await readImage(file));
      } catch (error) {
        message.error(error instanceof Error ? error.message : '读取图片失败');
      }
    }
    if (loaded.length === 0) {
      return;
    }
    setImages((prev) => {
      const next = [...prev, ...loaded];
      if (next.length > maxPendingImages) {
        message.error('一次最多发送 6 张图片');
        return next.slice(0, maxPendingImages);
      }
      return next;
    });
  }

  async function send(raw: string, attached = images) {
    const content = raw.trim();
    if ((!content && attached.length === 0) || sending || loadingHistory) {
      return;
    }
    const userItem: ChatItem = {
      id: `u-${Date.now()}`,
      role: 'user',
      text: content || '[图片]',
      images: attached.length > 0 ? attached : undefined,
    };
    setItems((prev) => [...prev, userItem]);
    setText('');
    setImages([]);
    setSending(true);
    setPendingConfirm(false);
    try {
      const res: AgentChatResult = await agentApi.chat(content, attached.length > 0 ? attached : undefined);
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
    <div
      style={{
        display: 'flex',
        flexDirection: 'column',
        height: 'calc(100vh - 132px)',
        minHeight: 460,
        background: '#fff',
      }}
    >
      <div
        style={{
          display: 'flex',
          alignItems: 'baseline',
          justifyContent: 'space-between',
          padding: '4px 8px 12px',
          borderBottom: '1px solid #f0f0f0',
        }}
      >
        <span style={{ fontSize: 16, fontWeight: 600, color: '#1a1a1a' }}>Agent对话</span>
        <Typography.Text type="secondary" style={{ fontSize: 13 }}>
          Ting云bot
        </Typography.Text>
      </div>

      <div style={{ flex: 1, overflow: 'auto', padding: '20px 12px 8px' }}>
        <div style={{ maxWidth: 760, margin: '0 auto' }}>
          {loadingHistory && <Typography.Text type="secondary">正在读取历史对话…</Typography.Text>}
          {!loadingHistory && items.length === 0 && (
            <div style={{ padding: '48px 8px', textAlign: 'center', color: 'rgba(0,0,0,0.45)' }}>
              有什么可以帮你的？
              <div style={{ marginTop: 8, fontSize: 13 }}>写操作会先请你确认，确认后才会执行。</div>
            </div>
          )}
          {items.map((item) => {
            const mine = item.role === 'user';
            return (
              <div
                key={item.id}
                style={{
                  display: 'flex',
                  justifyContent: mine ? 'flex-end' : 'flex-start',
                  marginBottom: mine ? 18 : 22,
                }}
              >
                <div
                  style={{
                    maxWidth: mine ? '72%' : '100%',
                    whiteSpace: mine ? 'pre-wrap' : 'normal',
                    wordBreak: 'break-word',
                    padding: mine ? '10px 16px' : '2px 2px',
                    borderRadius: mine ? 22 : 0,
                    background: mine ? '#f4f4f4' : 'transparent',
                    color: '#1a1a1a',
                    fontSize: 15,
                    lineHeight: 1.7,
                  }}
                >
                  {item.images && item.images.length > 0 && (
                    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: item.text && item.text !== '[图片]' ? 8 : 0 }}>
                      {item.images.map((src, i) => (
                        <img
                          key={`${item.id}-${i}`}
                          src={src}
                          alt="发送的图片"
                          style={{
                            display: 'block',
                            maxWidth: '100%',
                            maxHeight: 240,
                            borderRadius: 12,
                          }}
                        />
                      ))}
                    </div>
                  )}
                  {item.role === 'assistant' ? (
                    <MarkdownView text={item.text} />
                  ) : item.text !== '[图片]' || !item.images?.length ? (
                    item.text
                  ) : null}
                </div>
              </div>
            );
          })}
          {sending && (
            <Typography.Text type="secondary" style={{ fontSize: 14 }}>
              正在回复…
            </Typography.Text>
          )}
          <div ref={bottomRef} />
        </div>
      </div>

      <div style={{ padding: '8px 12px 12px' }}>
        <div style={{ maxWidth: 760, margin: '0 auto' }}>
          {pendingConfirm && (
            <Space style={{ marginBottom: 10 }}>
              <Button shape="round" type="primary" disabled={sending} onClick={() => send('确认', [])}>
                确认执行
              </Button>
              <Button shape="round" disabled={sending} onClick={() => send('取消', [])}>
                取消
              </Button>
            </Space>
          )}

          {images.length > 0 && (
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8, marginBottom: 8 }}>
              {images.map((src, i) => (
                <div key={`pending-${i}`} style={{ position: 'relative' }}>
                  <img src={src} alt="待发送图片" style={{ maxHeight: 64, maxWidth: 120, borderRadius: 10 }} />
                  <Button
                    type="text"
                    size="small"
                    onClick={() => setImages((prev) => prev.filter((_, idx) => idx !== i))}
                  >
                    移除
                  </Button>
                </div>
              ))}
            </div>
          )}

          <input
            ref={fileRef}
            type="file"
            accept="image/jpeg,image/png,image/gif,image/webp"
            hidden
            multiple
            onChange={(e) => {
              const files = Array.from(e.target.files ?? []);
              e.target.value = '';
              if (files.length === 0) {
                return;
              }
              void addImages(files);
            }}
          />

          <div
            style={{
              display: 'flex',
              alignItems: 'flex-end',
              gap: 6,
              border: '1px solid #e6e6e6',
              borderRadius: 26,
              padding: '6px 8px 6px 6px',
              background: '#fff',
              boxShadow: '0 1px 2px rgba(0,0,0,0.04)',
            }}
          >
            <Button
              type="text"
              shape="circle"
              icon={<PictureOutlined />}
              disabled={sending || loadingHistory}
              onClick={() => fileRef.current?.click()}
              aria-label="添加图片"
            />
            <Input.TextArea
              variant="borderless"
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder="发消息，或粘贴图片"
              onPaste={(e) => {
                const items = e.clipboardData?.items;
                if (!items) {
                  return;
                }
                const files: File[] = [];
                for (const item of items) {
                  if (item.kind === 'file' && item.type.startsWith('image/')) {
                    const file = item.getAsFile();
                    if (file) {
                      files.push(file);
                    }
                  }
                }
                if (files.length > 0) {
                  e.preventDefault();
                  void addImages(files);
                }
              }}
              autoSize={{ minRows: 1, maxRows: 8 }}
              disabled={sending || loadingHistory}
              style={{ flex: 1, padding: '6px 4px', fontSize: 15, resize: 'none' }}
              onPressEnter={(e) => {
                if (!e.shiftKey) {
                  e.preventDefault();
                  void send(text);
                }
              }}
            />
            <Button
              type="primary"
              shape="circle"
              icon={<SendOutlined />}
              loading={sending}
              disabled={loadingHistory || (!text.trim() && images.length === 0)}
              onClick={() => void send(text)}
              aria-label="发送"
            />
          </div>
        </div>
      </div>
    </div>
  );
}
