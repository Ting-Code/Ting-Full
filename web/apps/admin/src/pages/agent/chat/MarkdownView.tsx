import { Fragment, type CSSProperties, type ReactNode } from 'react';
import { parseMarkdown, type Block, type Inline } from './markdown';

const codeStyle: CSSProperties = {
  fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
  fontSize: '0.92em',
  padding: '1px 5px',
  borderRadius: 4,
  background: 'rgba(0,0,0,0.06)',
};

const blockGap: CSSProperties = { margin: '0 0 6px' };

function renderInline(nodes: Inline[], keyPrefix: string): ReactNode[] {
  return nodes.map((n, i) => {
    const key = `${keyPrefix}.${i}`;
    switch (n.type) {
      case 'text':
        return <Fragment key={key}>{n.text}</Fragment>;
      case 'code':
        return (
          <code key={key} style={codeStyle}>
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
        return (
          <a key={key} href={n.href} target="_blank" rel="noopener noreferrer" style={{ wordBreak: 'break-all' }}>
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
            style={{ maxWidth: '100%', maxHeight: 360, borderRadius: 6, verticalAlign: 'middle' }}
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
    const last = i === blocks.length - 1;
    const gap = last ? { margin: 0 } : blockGap;
    switch (b.type) {
      case 'p':
        return (
          <div key={key} style={gap}>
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
          <div key={key} style={{ ...gap, fontWeight: 600, fontSize: b.level <= 2 ? '1.08em' : '1em' }}>
            {renderInline(b.children, key)}
          </div>
        );
      case 'code':
        return (
          <pre
            key={key}
            style={{
              ...gap,
              ...codeStyle,
              padding: '8px 10px',
              overflowX: 'auto',
              whiteSpace: 'pre',
            }}
          >
            {b.text}
          </pre>
        );
      case 'quote':
        return (
          <blockquote
            key={key}
            style={{ ...gap, marginLeft: 0, paddingLeft: 10, borderLeft: '3px solid rgba(0,0,0,0.15)', opacity: 0.85 }}
          >
            {renderBlocks(b.blocks, key)}
          </blockquote>
        );
      case 'list': {
        const isTask = b.items.some((item) => item.task !== undefined);
        const items = b.items.map((item, j) => (
          <li key={j} style={item.task !== undefined ? { listStyle: 'none', marginLeft: -18 } : undefined}>
            {item.task !== undefined && (
              <input type="checkbox" checked={item.task} disabled readOnly style={{ marginRight: 6, verticalAlign: 'middle' }} />
            )}
            {renderInline(item.content, `${key}.${j}`)}
          </li>
        ));
        const style: CSSProperties = { ...gap, paddingLeft: 22, ...(isTask ? { listStyle: 'none' } : {}) };
        return b.ordered ? (
          <ol key={key} start={b.start} style={style}>
            {items}
          </ol>
        ) : (
          <ul key={key} style={style}>
            {items}
          </ul>
        );
      }
      case 'table': {
        const cell: CSSProperties = { border: '1px solid rgba(0,0,0,0.15)', padding: '4px 8px', verticalAlign: 'top' };
        return (
          <div key={key} style={{ ...gap, overflowX: 'auto' }}>
            <table style={{ borderCollapse: 'collapse', fontSize: '0.95em' }}>
              <thead>
                <tr>
                  {b.header.map((h, j) => (
                    <th key={j} style={{ ...cell, background: 'rgba(0,0,0,0.04)', textAlign: b.align[j] ?? 'left' }}>
                      {renderInline(h, `${key}.h.${j}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {b.rows.map((row, r) => (
                  <tr key={r}>
                    {row.map((c, j) => (
                      <td key={j} style={{ ...cell, textAlign: b.align[j] ?? 'left' }}>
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
        return <hr key={key} style={{ ...gap, border: 0, borderTop: '1px solid rgba(0,0,0,0.15)' }} />;
    }
  });
}

// MarkdownView 把助理回复按 Markdown 显示。只生成 React 元素，不使用 innerHTML。
export function MarkdownView({ text }: { text: string }) {
  return <div style={{ whiteSpace: 'normal' }}>{renderBlocks(parseMarkdown(text), 'b')}</div>;
}
