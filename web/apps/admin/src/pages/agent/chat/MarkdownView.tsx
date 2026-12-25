import { agentApi } from '@app/shared';
import { Fragment, type ReactNode } from 'react';
import { parseMarkdown, type Block, type Inline } from './markdown';

function renderInline(nodes: Inline[], keyPrefix: string): ReactNode[] {
  return nodes.map((n, i) => {
    const key = `${keyPrefix}.${i}`;
    switch (n.type) {
      case 'text':
        return <Fragment key={key}>{n.text}</Fragment>;
      case 'code':
        return (
          <code key={key} className="agent-md-code">
            {n.text}
          </code>
        );
      case 'strong':
        return <strong key={key}>{renderInline(n.children, key)}</strong>;
      case 'em':
        return <em key={key}>{renderInline(n.children, key)}</em>;
      case 'del':
        return <del key={key}>{renderInline(n.children, key)}</del>;
      case 'link':
        if (n.href.startsWith('claw-file:')) {
          const fileId = n.href.slice('claw-file:'.length);
          return (
            <a
              key={key}
              href="#"
              className="agent-md-file"
              onClick={(e) => {
                e.preventDefault();
                void downloadClawFile(fileId, inlineText(n.children));
              }}
            >
              📎 {renderInline(n.children, key)}
            </a>
          );
        }
        return (
          <a key={key} href={n.href} target="_blank" rel="noopener noreferrer">
            {renderInline(n.children, key)}
          </a>
        );
      case 'image':
        return (
          <img
            key={key}
            src={n.src}
            alt={n.alt}
            loading="lazy"
            referrerPolicy="no-referrer"
            className="agent-md-img"
          />
        );
      case 'br':
        return <br key={key} />;
    }
  });
}

function renderBlocks(blocks: Block[], keyPrefix: string): ReactNode[] {
  return blocks.map((b, i) => {
    const key = `${keyPrefix}.${i}`;
    switch (b.type) {
      case 'p':
        return (
          <div key={key}>
            {b.lines.map((line, j) => (
              <Fragment key={j}>
                {j > 0 && <br />}
                {renderInline(line, `${key}.${j}`)}
              </Fragment>
            ))}
          </div>
        );
      case 'heading':
        return (
          <div key={key} className={`agent-md-h agent-md-h${b.level}`}>
            {renderInline(b.children, key)}
          </div>
        );
      case 'code':
        return (
          <pre key={key} className="agent-md-pre">
            {b.text}
          </pre>
        );
      case 'quote':
        return (
          <blockquote key={key} className="agent-md-quote">
            {renderBlocks(b.blocks, key)}
          </blockquote>
        );
      case 'list': {
        const isTask = b.items.some((item) => item.task !== undefined);
        const items = b.items.map((item, j) => (
          <li key={j} className={item.task !== undefined ? 'agent-md-task-item' : undefined}>
            {item.task !== undefined && (
              <input type="checkbox" checked={item.task} disabled readOnly style={{ marginRight: 6, verticalAlign: 'middle' }} />
            )}
            {renderInline(item.content, `${key}.${j}`)}
          </li>
        ));
        const className = `agent-md-list${isTask ? ' agent-md-task' : ''}`;
        return b.ordered ? (
          <ol key={key} start={b.start} className={className}>
            {items}
          </ol>
        ) : (
          <ul key={key} className={className}>
            {items}
          </ul>
        );
      }
      case 'table': {
        return (
          <div key={key} className="agent-md-table-wrap">
            <table className="agent-md-table">
              <thead>
                <tr>
                  {b.header.map((h, j) => (
                    <th key={j} style={{ textAlign: b.align[j] ?? 'left' }}>
                      {renderInline(h, `${key}.h.${j}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {b.rows.map((row, r) => (
                  <tr key={r}>
                    {row.map((c, j) => (
                      <td key={j} style={{ textAlign: b.align[j] ?? 'left' }}>
                        {renderInline(c, `${key}.${r}.${j}`)}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        );
      }
      case 'hr':
        return <hr key={key} className="agent-md-hr" />;
    }
  });
}


function inlineText(nodes: Inline[]): string {
  return nodes
    .map((n) => {
      switch (n.type) {
        case 'text':
        case 'code':
          return n.text;
        case 'strong':
        case 'em':
        case 'del':
        case 'link':
          return inlineText(n.children);
        default:
          return '';
      }
    })
    .join('');
}

async function downloadClawFile(id: string, name: string) {
  try {
    const blob = await agentApi.downloadFile(id);
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name || 'file';
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  } catch (error) {
    const msg = error instanceof Error ? error.message : '下载失败';
    window.alert(msg);
  }
}

// MarkdownView 把助理回复按 Markdown 显示。只生成 React 元素，不使用 innerHTML。
// 颜色由 chat.css 里的变量决定，浅色和暗色共用同一套结构。
export function MarkdownView({ text }: { text: string }) {
  return <div className="agent-md">{renderBlocks(parseMarkdown(text), 'b')}</div>;
}
