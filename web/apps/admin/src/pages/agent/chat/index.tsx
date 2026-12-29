import { BookOutlined, ClockCircleOutlined, PaperClipOutlined, PictureOutlined, ReloadOutlined, SendOutlined, StopOutlined } from '@ant-design/icons';
import { agentApi, type AgentChatResult, type AgentScheduleItem, type AgentSkillItem } from '@app/shared';
import { App, Button, Drawer, Empty, Input } from 'antd';
import { useEffect, useRef, useState } from 'react';
import { MarkdownView } from './MarkdownView';
import './chat.css';

type ChatItem = {
  id: string;
  role: 'user' | 'assistant';
  text: string;
  images?: string[];
  files?: string[];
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
const maxPendingFiles = 3;
const maxFileBytes = 8 * 1024 * 1024;

type PendingFile = { name: string; data: string; size: number };

function readAnyFile(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    if (file.size > maxFileBytes) {
      reject(new Error(`「${file.name}」太大，单个文件最多 8MB`));
      return;
    }
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.onerror = () => reject(new Error(`读取「${file.name}」失败`));
    reader.readAsDataURL(file);
  });
}

function formatSize(n: number): string {
  if (n >= 1024 * 1024) {
    return `${(n / 1024 / 1024).toFixed(1)}MB`;
  }
  return `${Math.max(1, Math.round(n / 1024))}KB`;
}

export default function AgentChatPage() {
  const { message } = App.useApp();
  const [items, setItems] = useState<ChatItem[]>([]);
  const [text, setText] = useState('');
  const [images, setImages] = useState<string[]>([]);
  const fileRef = useRef<HTMLInputElement>(null);
  const docRef = useRef<HTMLInputElement>(null);
  const [files, setFiles] = useState<PendingFile[]>([]);
  const [sending, setSending] = useState(false);
  // 正在生成的回答：随流式增量逐步变长；null 表示还没有可显示的文字。
  const [partial, setPartial] = useState<string | null>(null);
  const partialRef = useRef('');
  const abortRef = useRef<AbortController | null>(null);
  const [pendingConfirm, setPendingConfirm] = useState(false);
  const [loadingHistory, setLoadingHistory] = useState(true);
  const bottomRef = useRef<HTMLDivElement>(null);
  const [scheduleOpen, setScheduleOpen] = useState(false);
  const [schedules, setSchedules] = useState<AgentScheduleItem[]>([]);
  const [scheduleLoading, setScheduleLoading] = useState(false);
  const [scheduleError, setScheduleError] = useState('');
  const [skillOpen, setSkillOpen] = useState(false);
  const [skills, setSkills] = useState<AgentSkillItem[]>([]);
  const [skillLoading, setSkillLoading] = useState(false);
  const [skillError, setSkillError] = useState('');

  const loadSchedules = async () => {
    setScheduleLoading(true);
    setScheduleError('');
    try {
      const res = await agentApi.schedules();
      setSchedules(res.schedules ?? []);
    } catch (error) {
      setScheduleError(error instanceof Error ? error.message : '读取定时任务失败');
    } finally {
      setScheduleLoading(false);
    }
  };


  const loadSkills = async () => {
    setSkillLoading(true);
    setSkillError("");
    try {
      const res = await agentApi.skills();
      setSkills(res.skills ?? []);
    } catch (error) {
      setSkillError(error instanceof Error ? error.message : "读取技能失败");
    } finally {
      setSkillLoading(false);
    }
  };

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
        if (res.digest && res.digest.trim()) {
          restored.unshift({
            id: 'h-digest',
            role: 'assistant',
            text: '更早对话摘要：\n' + res.digest.trim(),
          });
        }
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

  async function addFiles(list: File[]) {
    const loaded: PendingFile[] = [];
    for (const file of list) {
      if (imageTypes.has(file.type)) {
        // 图片仍按图片发送，交给模型看图。
        void addImages([file]);
        continue;
      }
      try {
        loaded.push({ name: file.name, data: await readAnyFile(file), size: file.size });
      } catch (error) {
        message.error(error instanceof Error ? error.message : '读取文件失败');
      }
    }
    if (loaded.length === 0) {
      return;
    }
    setFiles((prev) => {
      const next = [...prev, ...loaded];
      if (next.length > maxPendingFiles) {
        message.error('一次最多发送 3 个文件（与图片合计编码后约 16MB）');
        return next.slice(0, maxPendingFiles);
      }
      return next;
    });
  }

  async function send(raw: string, attached = images, attachedFiles = files, opts?: { keepDraft?: boolean }) {
    const content = raw.trim();
    if ((!content && attached.length === 0 && attachedFiles.length === 0) || sending || loadingHistory) {
      return;
    }
    const keepDraft = !!opts?.keepDraft;
    const userItem: ChatItem = {
      id: `u-${Date.now()}`,
      role: 'user',
      text: content || (attached.length > 0 ? '[图片]' : '[文件]'),
      images: attached.length > 0 ? attached : undefined,
      files: attachedFiles.length > 0 ? attachedFiles.map((f) => f.name) : undefined,
    };
    setItems((prev) => [...prev, userItem]);
    const prevText = text;
    const prevImages = images;
    const prevFiles = files;
    if (!keepDraft) {
      setText('');
      setImages([]);
      setFiles([]);
    }
    setSending(true);
    setPartial(null);
    partialRef.current = '';
    setPendingConfirm(false);
    const ac = new AbortController();
    abortRef.current = ac;
    try {
      const res: AgentChatResult = await agentApi.chatStream(
        content,
        attached.length > 0 ? attached : undefined,
        attachedFiles.length > 0 ? attachedFiles.map((f) => ({ name: f.name, data: f.data })) : undefined,
        { signal: ac.signal },
        {
          onDelta: (piece) => {
            partialRef.current += piece;
            setPartial(partialRef.current);
          },
          onReset: () => {
            partialRef.current = '';
            setPartial(null);
          },
        },
      );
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
      void agentApi
        .schedules()
        .then((r) => setSchedules(r.schedules ?? []))
        .catch(() => undefined);
      void agentApi
        .skills()
        .then((r) => setSkills(r.skills ?? []))
        .catch(() => undefined);
    } catch (error) {
      if (ac.signal.aborted) {
        const shown = partialRef.current.trim();
        setItems((prev) => [
          ...prev,
          ...(shown ? [{ id: `p-${Date.now()}`, role: 'assistant' as const, text: shown }] : []),
          { id: `a-${Date.now()}`, role: 'assistant', text: '已停止生成。' },
        ]);
      } else {
        const msg = error instanceof Error ? error.message : '发送失败';
        message.error(msg);
        setItems((prev) => [
          ...prev,
          { id: `a-${Date.now()}`, role: 'assistant', text: `出错了：${msg}` },
        ]);
        // 发送失败时恢复输入和附件，避免用户重写。
        if (!keepDraft) {
          setText(prevText);
          setImages(prevImages);
          setFiles(prevFiles);
        }
      }
    } finally {
      if (abortRef.current === ac) {
        abortRef.current = null;
      }
      setSending(false);
      setPartial(null);
      partialRef.current = '';
    }
  }

  function stopGenerating() {
    abortRef.current?.abort();
  }


  return (
    <div className="agent-chat">
      <div className="agent-chat-header">
        <div className="agent-chat-title">
          <strong>Agent对话</strong>
          <span>Ting云bot</span>
        </div>
        <div className="agent-chat-header-actions">
          <Button
            icon={<BookOutlined />}
            onClick={() => {
              setSkillOpen(true);
              void loadSkills();
            }}
          >
            技能
          </Button>
          <Button
            icon={<ClockCircleOutlined />}
            onClick={() => {
              setScheduleOpen(true);
              void loadSchedules();
            }}
          >
            定时任务
          </Button>
        </div>
      </div>

      <Drawer
        title="定时任务"
        placement="right"
        className="agent-chat-drawer"
        open={scheduleOpen}
        onClose={() => setScheduleOpen(false)}
        extra={
          <Button
            type="text"
            icon={<ReloadOutlined />}
            loading={scheduleLoading}
            onClick={() => void loadSchedules()}
            aria-label="刷新定时任务"
          />
        }
      >
        <div className="agent-chat-muted" style={{ marginBottom: 12 }}>
          这里列出你在网页对话里创建的定时任务。时间均为 Asia/Singapore。要新建或取消，直接在对话里告诉助理。
        </div>
        {scheduleError ? (
          <div className="agent-chat-muted">{scheduleError}</div>
        ) : !scheduleLoading && schedules.length === 0 ? (
          <Empty description="还没有定时任务" />
        ) : (
          <ul className="agent-schedule-list">
            {schedules.map((job) => (
              <li key={job.id} className="agent-schedule-item">
                <div className="agent-schedule-title">{job.title || job.instruction}</div>
                {job.title && job.instruction && job.instruction !== job.title && (
                  <div className="agent-schedule-instruction">{job.instruction}</div>
                )}
                <div className="agent-schedule-meta">
                  <span>{job.when}</span>
                  <span>下次执行：{job.nextRun}</span>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Drawer>


      <Drawer
        title="技能"
        placement="right"
        className="agent-chat-drawer"
        open={skillOpen}
        onClose={() => setSkillOpen(false)}
        extra={
          <Button
            type="text"
            icon={<ReloadOutlined />}
            loading={skillLoading}
            onClick={() => void loadSkills()}
            aria-label="刷新技能"
          />
        }
      >
        <div className="agent-chat-muted" style={{ marginBottom: 12 }}>
          这里列出你已保存的技能（做法）。名称、用途和步骤只读展示；要新建或删除，直接在对话里告诉助理。
        </div>
        {skillError ? (
          <div className="agent-chat-muted">{skillError}</div>
        ) : !skillLoading && skills.length === 0 ? (
          <Empty description="还没有保存的技能" />
        ) : (
          <ul className="agent-schedule-list">
            {skills.map((sk) => (
              <li key={sk.name} className="agent-schedule-item">
                <div className="agent-schedule-title">{sk.name}</div>
                {sk.summary && <div className="agent-schedule-instruction">{sk.summary}</div>}
                {sk.steps && (
                  <pre className="agent-schedule-instruction" style={{ whiteSpace: 'pre-wrap', marginTop: 8 }}>
                    {sk.steps}
                  </pre>
                )}
              </li>
            ))}
          </ul>
        )}
      </Drawer>

      <div className="agent-chat-list">
        <div className="agent-chat-inner">
          {loadingHistory && <span className="agent-chat-muted">正在读取历史对话…</span>}
          {!loadingHistory && items.length === 0 && (
            <div className="agent-chat-empty">
              有什么可以帮你的？
              <div>写操作会先请你确认，确认后才会执行。</div>
            </div>
          )}
          {items.map((item) => {
            const mine = item.role === 'user';
            const showText = !(item.text === '[图片]' && item.images?.length) && !(item.text === '[文件]' && item.files?.length);
            return (
              <div key={item.id} className={`agent-chat-row ${mine ? 'is-user' : 'is-assistant'}`}>
                <div className="agent-chat-bubble">
                  {item.images && item.images.length > 0 && (
                    <div
                      className="agent-chat-images"
                      style={{ marginBottom: showText ? 8 : 0 }}
                    >
                      {item.images.map((src, i) => (
                        <img key={`${item.id}-${i}`} src={src} alt="发送的图片" />
                      ))}
                    </div>
                  )}
                  {item.files && item.files.length > 0 && (
                    <div className="agent-chat-files" style={{ marginBottom: showText ? 6 : 0 }}>
                      {item.files.map((name, i) => (
                        <div key={`${item.id}-f-${i}`}>📎 {name}</div>
                      ))}
                    </div>
                  )}
                  {item.role === 'assistant' ? (
                    <MarkdownView text={item.text} />
                  ) : showText ? (
                    item.text
                  ) : null}
                </div>
              </div>
            );
          })}
          {sending && partial !== null && partial !== '' && (
            <div className="agent-chat-row is-assistant">
              <div className="agent-chat-bubble" aria-live="polite">
                <MarkdownView text={partial} />
              </div>
            </div>
          )}
          {sending && !(partial !== null && partial !== '') && (
            <div className="agent-chat-row is-assistant">
              <div className="agent-chat-typing" role="status" aria-label="正在回复">
                <i />
                <i />
                <i />
                <span style={{ marginLeft: 4 }}>正在回复…</span>
              </div>
            </div>
          )}
          <div ref={bottomRef} />
        </div>
      </div>

      <div className="agent-chat-footer">
        <div className="agent-chat-inner">
          {pendingConfirm && (
            <div className="agent-chat-confirm">
              <Button shape="round" type="primary" disabled={sending} onClick={() => send('确认', [], [], { keepDraft: true })}>
                确认执行
              </Button>
              <Button shape="round" disabled={sending} onClick={() => send('取消', [], [], { keepDraft: true })}>
                取消
              </Button>
            </div>
          )}

          {images.length > 0 && (
            <div className="agent-chat-pending">
              {images.map((src, i) => (
                <div key={`pending-${i}`} className="agent-chat-pending-item">
                  <img src={src} alt="待发送图片" />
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

          {files.length > 0 && (
            <div className="agent-chat-pending">
              {files.map((f, i) => (
                <div key={`pending-file-${i}`} className="agent-chat-pending-file">
                  <span>
                    📎 {f.name}（{formatSize(f.size)}）
                  </span>
                  <Button
                    type="text"
                    size="small"
                    onClick={() => setFiles((prev) => prev.filter((_, idx) => idx !== i))}
                  >
                    移除
                  </Button>
                </div>
              ))}
            </div>
          )}

          <input
            ref={docRef}
            type="file"
            hidden
            multiple
            onChange={(e) => {
              const list = Array.from(e.target.files ?? []);
              e.target.value = '';
              if (list.length > 0) {
                void addFiles(list);
              }
            }}
          />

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

          <div className="agent-chat-composer">
            <Button
              type="text"
              shape="circle"
              icon={<PictureOutlined />}
              disabled={sending || loadingHistory}
              onClick={() => fileRef.current?.click()}
              aria-label="添加图片"
            />
            <Button
              type="text"
              shape="circle"
              icon={<PaperClipOutlined />}
              disabled={sending || loadingHistory}
              onClick={() => docRef.current?.click()}
              aria-label="添加文件"
              title="添加文件（文档、表格、日志等，最多 3 个，每个 8MB）"
            />
            <Input.TextArea
              variant="borderless"
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder="发消息，或粘贴图片/文件"
              onPaste={(e) => {
                const items = e.clipboardData?.items;
                if (!items) {
                  return;
                }
                const pastedImages: File[] = [];
                const pastedFiles: File[] = [];
                for (const item of items) {
                  if (item.kind !== 'file') {
                    continue;
                  }
                  const file = item.getAsFile();
                  if (!file) {
                    continue;
                  }
                  if (item.type.startsWith('image/') || imageTypes.has(file.type)) {
                    pastedImages.push(file);
                  } else {
                    pastedFiles.push(file);
                  }
                }
                if (pastedImages.length > 0 || pastedFiles.length > 0) {
                  e.preventDefault();
                  if (pastedImages.length > 0) {
                    void addImages(pastedImages);
                  }
                  if (pastedFiles.length > 0) {
                    void addFiles(pastedFiles);
                  }
                }
              }}
              autoSize={{ minRows: 1, maxRows: 8 }}
              disabled={sending || loadingHistory}
              onPressEnter={(e) => {
                if (!e.shiftKey) {
                  e.preventDefault();
                  void send(text);
                }
              }}
            />
            {sending ? (
              <Button
                type="primary"
                danger
                shape="circle"
                icon={<StopOutlined />}
                onClick={stopGenerating}
                aria-label="停止"
                title="停止生成"
              />
            ) : (
              <Button
                type="primary"
                shape="circle"
                icon={<SendOutlined />}
                disabled={loadingHistory || (!text.trim() && images.length === 0 && files.length === 0)}
                onClick={() => void send(text)}
                aria-label="发送"
              />
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
