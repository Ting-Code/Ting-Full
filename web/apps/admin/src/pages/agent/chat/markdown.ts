// 轻量 Markdown 解析：覆盖助理回复里常见的写法（标题、列表、任务列表、代码、引用、表格、分割线、加粗、斜体、删除线、链接、图片）。
// 输出是数据而不是 HTML，由页面用 React 元素渲染，原文里的 HTML 只会当普通文字显示。

export type Inline =
  | { type: 'text'; text: string }
  | { type: 'code'; text: string }
  | { type: 'strong'; children: Inline[] }
  | { type: 'em'; children: Inline[] }
  | { type: 'del'; children: Inline[] }
  | { type: 'link'; href: string; children: Inline[] }
  | { type: 'image'; src: string; alt: string }
  | { type: 'br' };

export type Block =
  | { type: 'p'; lines: Inline[][] }
  | { type: 'heading'; level: number; children: Inline[] }
  | { type: 'code'; text: string }
  | { type: 'quote'; blocks: Block[] }
  | { type: 'list'; ordered: boolean; start: number; items: ListItem[] }
  | { type: 'table'; header: Inline[][]; rows: Inline[][][]; align: TableAlign[] }
  | { type: 'hr' };

// ListItem 的 task 只在任务列表项上出现：true 已完成，false 未完成。
export type ListItem = { content: Inline[]; task?: boolean };
export type TableAlign = 'left' | 'center' | 'right' | null;

const fenceRe = /^\s{0,3}```/;
const headingRe = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/;
const quoteRe = /^\s{0,3}>\s?(.*)$/;
const ulRe = /^\s*[-*+]\s+(.*)$/;
const olRe = /^\s*(\d{1,9})[.)]\s+(.*)$/;
const hrRe = /^\s{0,3}([-*_])(\s*\1){2,}\s*$/;
const taskRe = /^\[([ xX])\]\s+(.*)$/;
const tableSepRe = /^\s*\|?\s*:?-{1,}:?\s*(?:\|\s*:?-{1,}:?\s*)+\|?\s*$|^\s*\|\s*:?-{1,}:?\s*\|\s*$/;

function isBlockStart(line: string): boolean {
  return (
    fenceRe.test(line) ||
    headingRe.test(line) ||
    quoteRe.test(line) ||
    ulRe.test(line) ||
    olRe.test(line) ||
    hrRe.test(line)
  );
}

function isTableStart(lines: string[], i: number): boolean {
  return i + 1 < lines.length && lines[i].includes('|') && lines[i].trim() !== '' && tableSepRe.test(lines[i + 1]);
}

// splitTableRow 按未转义的 | 拆分一行，去掉首尾的 |。
function splitTableRow(line: string): string[] {
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|') && !s.endsWith('\\|')) s = s.slice(0, -1);
  const cells: string[] = [];
  let buf = '';
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === '\\' && s[i + 1] === '|') {
      buf += '|';
      i++;
      continue;
    }
    if (c === '|') {
      cells.push(buf.trim());
      buf = '';
      continue;
    }
    buf += c;
  }
  cells.push(buf.trim());
  return cells;
}

function parseAlign(cell: string): TableAlign {
  const c = cell.trim();
  const left = c.startsWith(':');
  const right = c.endsWith(':');
  if (left && right) return 'center';
  if (right) return 'right';
  if (left) return 'left';
  return null;
}

export function parseMarkdown(src: string): Block[] {
  const lines = src.replace(/\r\n?/g, '\n').split('\n');
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (line.trim() === '') {
      i++;
      continue;
    }
    if (fenceRe.test(line)) {
      const body: string[] = [];
      i++;
      while (i < lines.length && !fenceRe.test(lines[i])) {
        body.push(lines[i]);
        i++;
      }
      i++; // 跳过结束围栏；没有结束围栏时到文末为止
      blocks.push({ type: 'code', text: body.join('\n') });
      continue;
    }
    if (hrRe.test(line)) {
      blocks.push({ type: 'hr' });
      i++;
      continue;
    }
    if (isTableStart(lines, i)) {
      const header = splitTableRow(line).map((c) => parseInline(c));
      const align = splitTableRow(lines[i + 1]).map(parseAlign);
      i += 2;
      const rows: Inline[][][] = [];
      while (i < lines.length && lines[i].trim() !== '' && lines[i].includes('|') && !fenceRe.test(lines[i])) {
        const cells = splitTableRow(lines[i]);
        // 列数与表头对齐：少的补空，多的并入最后一列
        while (cells.length < header.length) cells.push('');
        if (cells.length > header.length && header.length > 0) {
          cells.splice(header.length - 1, cells.length - header.length + 1, cells.slice(header.length - 1).join(' | '));
        }
        rows.push(cells.map((c) => parseInline(c)));
        i++;
      }
      blocks.push({ type: 'table', header, rows, align });
      continue;
    }
    const h = headingRe.exec(line);
    if (h) {
      blocks.push({ type: 'heading', level: h[1].length, children: parseInline(h[2]) });
      i++;
      continue;
    }
    if (quoteRe.test(line)) {
      const inner: string[] = [];
      while (i < lines.length) {
        const q = quoteRe.exec(lines[i]);
        if (!q) break;
        inner.push(q[1]);
        i++;
      }
      blocks.push({ type: 'quote', blocks: parseMarkdown(inner.join('\n')) });
      continue;
    }
    const ol = olRe.exec(line);
    const ul = ulRe.exec(line);
    if (ol || ul) {
      const ordered = !!ol;
      const start = ol ? Number(ol[1]) : 1;
      const items: ListItem[] = [];
      while (i < lines.length) {
        if (!ordered && hrRe.test(lines[i])) break;
        const m = ordered ? olRe.exec(lines[i]) : ulRe.exec(lines[i]);
        if (m) {
          let body = ordered ? m[2] : m[1];
          const item: ListItem = { content: [] };
          const t = !ordered ? taskRe.exec(body) : null;
          if (t) {
            item.task = t[1].toLowerCase() === 'x';
            body = t[2];
          }
          item.content = parseInline(body);
          items.push(item);
          i++;
          continue;
        }
        // 列表项的续行（缩进的普通文字）接到上一项后面
        if (items.length > 0 && /^\s+\S/.test(lines[i]) && !isBlockStart(lines[i])) {
          const last = items[items.length - 1].content;
          last.push({ type: 'br' }, ...parseInline(lines[i].trim()));
          i++;
          continue;
        }
        break;
      }
      blocks.push({ type: 'list', ordered, start, items });
      continue;
    }
    const para: Inline[][] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      (para.length === 0 || (!isBlockStart(lines[i]) && !isTableStart(lines, i)))
    ) {
      para.push(parseInline(lines[i]));
      i++;
    }
    blocks.push({ type: 'p', lines: para });
  }
  return blocks;
}

const wordChar = /[\p{L}\p{N}]/u;

function findClose(src: string, marker: string, from: number): number {
  let idx = src.indexOf(marker, from);
  while (idx !== -1 && src[idx - 1] === ' ') {
    idx = src.indexOf(marker, idx + marker.length);
  }
  return idx;
}

export function parseInline(src: string): Inline[] {
  const out: Inline[] = [];
  let buf = '';
  const flush = () => {
    if (buf) {
      out.push({ type: 'text', text: buf });
      buf = '';
    }
  };
  let i = 0;
  while (i < src.length) {
    const c = src[i];
    if (c === '\\' && i + 1 < src.length && /[\\`*_{}[\]()#+\-.!~>]/.test(src[i + 1])) {
      buf += src[i + 1];
      i += 2;
      continue;
    }
    if (c === '`') {
      const end = src.indexOf('`', i + 1);
      if (end > i + 1) {
        flush();
        out.push({ type: 'code', text: src.slice(i + 1, end) });
        i = end + 1;
        continue;
      }
    }
    if (src.startsWith('**', i) || src.startsWith('__', i)) {
      const marker = src.slice(i, i + 2);
      const end = findClose(src, marker, i + 2);
      const inner = end > i + 2 ? src.slice(i + 2, end) : '';
      const underscoreOK = marker === '**' || !wordChar.test(src[i - 1] ?? '');
      if (inner && inner[0] !== ' ' && underscoreOK) {
        flush();
        out.push({ type: 'strong', children: parseInline(inner) });
        i = end + 2;
        continue;
      }
    }
    if (src.startsWith('~~', i)) {
      const end = findClose(src, '~~', i + 2);
      const inner = end > i + 2 ? src.slice(i + 2, end) : '';
      if (inner && inner[0] !== ' ') {
        flush();
        out.push({ type: 'del', children: parseInline(inner) });
        i = end + 2;
        continue;
      }
    }
    if (c === '*' || c === '_') {
      const end = findClose(src, c, i + 1);
      const inner = end > i + 1 ? src.slice(i + 1, end) : '';
      const boundaryOK = c === '*' || (!wordChar.test(src[i - 1] ?? '') && !wordChar.test(src[end + 1] ?? ''));
      if (inner && inner[0] !== ' ' && !inner.includes(c) && boundaryOK) {
        flush();
        out.push({ type: 'em', children: parseInline(inner) });
        i = end + 1;
        continue;
      }
    }
    if (c === '!' && src[i + 1] === '[') {
      const m = /^!\[([^\]\n]*)\]\(((?:[^()\s]|\([^()\s]*\))+)\)/.exec(src.slice(i));
      if (m) {
        flush();
        const imgSrc = safeHref(m[2]);
        if (imgSrc) {
          out.push({ type: 'image', src: imgSrc, alt: m[1] });
        } else if (m[1]) {
          // 非 http(s) 图片不加载，只显示替代文字
          out.push({ type: 'text', text: m[1] });
        }
        i += m[0].length;
        continue;
      }
    }
    if (c === '[') {
      const m = /^\[([^\]\n]+)\]\(((?:[^()\s]|\([^()\s]*\))+)\)/.exec(src.slice(i));
      if (m) {
        flush();
        const href = safeHref(m[2]);
        if (href) {
          out.push({ type: 'link', href, children: parseInline(m[1]) });
        } else {
          out.push(...parseInline(m[1]));
        }
        i += m[0].length;
        continue;
      }
    }
    if (src.startsWith('http://', i) || src.startsWith('https://', i)) {
      const m = /^https?:\/\/[^\s<>"'）)，。；：！？、]+/.exec(src.slice(i));
      if (m && !wordChar.test(src[i - 1] ?? '')) {
        const url = m[0].replace(/[.,;:!?，。；：！？]+$/, '');
        flush();
        out.push({ type: 'link', href: url, children: [{ type: 'text', text: url }] });
        i += url.length;
        continue;
      }
    }
    buf += c;
    i++;
  }
  flush();
  return out;
}

// safeHref 只放行 http/https 链接，javascript: 等其它协议只显示文字。
export function safeHref(href: string): string | null {
  return /^https?:\/\//i.test(href) ? href : null;
}
