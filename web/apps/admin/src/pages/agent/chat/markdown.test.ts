import { describe, expect, it } from 'vitest';
import { parseInline, parseMarkdown, safeHref } from './markdown';

describe('parseMarkdown', () => {
  it('parses bold used in summaries', () => {
    expect(parseInline('目录里有 **项目信息** 和 **Ting-Full**')).toEqual([
      { type: 'text', text: '目录里有 ' },
      { type: 'strong', children: [{ type: 'text', text: '项目信息' }] },
      { type: 'text', text: ' 和 ' },
      { type: 'strong', children: [{ type: 'text', text: 'Ting-Full' }] },
    ]);
  });

  it('keeps unmatched markers and snake_case as plain text', () => {
    expect(parseInline('2 * 3 * 4')).toEqual([{ type: 'text', text: '2 * 3 * 4' }]);
    expect(parseInline('字段 user_open_id 和 chat_id')).toEqual([{ type: 'text', text: '字段 user_open_id 和 chat_id' }]);
    expect(parseInline('**没闭合')).toEqual([{ type: 'text', text: '**没闭合' }]);
  });

  it('parses inline code, italic and escaped markers', () => {
    expect(parseInline('执行 `im +chat-list` 命令')).toEqual([
      { type: 'text', text: '执行 ' },
      { type: 'code', text: 'im +chat-list' },
      { type: 'text', text: ' 命令' },
    ]);
    expect(parseInline('*斜体* 和 \\*不是斜体\\*')).toEqual([
      { type: 'em', children: [{ type: 'text', text: '斜体' }] },
      { type: 'text', text: ' 和 *不是斜体*' },
    ]);
  });

  it('only links http/https URLs', () => {
    expect(safeHref('javascript:alert(1)')).toBeNull();
    expect(parseInline('[点我](javascript:alert(1))')).toEqual([{ type: 'text', text: '点我' }]);
    expect(parseInline('见 [文档](https://example.com/a)。')).toEqual([
      { type: 'text', text: '见 ' },
      { type: 'link', href: 'https://example.com/a', children: [{ type: 'text', text: '文档' }] },
      { type: 'text', text: '。' },
    ]);
    expect(parseInline('打开 https://example.com/x，看看')).toEqual([
      { type: 'text', text: '打开 ' },
      { type: 'link', href: 'https://example.com/x', children: [{ type: 'text', text: 'https://example.com/x' }] },
      { type: 'text', text: '，看看' },
    ]);
  });

  it('treats raw HTML as text', () => {
    // 原始 HTML 不会变成图片元素，只会按文字（其中的网址仍按普通链接规则处理）显示
    expect(parseInline('<img src=x onerror=alert(1)>').every((n) => n.type === 'text')).toBe(true);
  });

  it('parses headings, lists, quotes and code blocks', () => {
    const blocks = parseMarkdown(
      ['## 摘要', '- 第一点', '- 第二点', '  续行', '', '1. 甲', '2. 乙', '', '> 引用', '', '```', 'line1', 'line2', '```', '结尾'].join('\n'),
    );
    expect(blocks.map((b) => b.type)).toEqual(['heading', 'list', 'list', 'quote', 'code', 'p']);
    const list = blocks[1];
    if (list.type !== 'list') throw new Error('list');
    expect(list.ordered).toBe(false);
    expect(list.items).toHaveLength(2);
    expect(list.items[1].content).toEqual([{ type: 'text', text: '第二点' }, { type: 'br' }, { type: 'text', text: '续行' }]);
    const ol = blocks[2];
    if (ol.type !== 'list') throw new Error('ol');
    expect(ol.ordered).toBe(true);
    expect(ol.start).toBe(1);
    const code = blocks[4];
    if (code.type !== 'code') throw new Error('code');
    expect(code.text).toBe('line1\nline2');
  });

  it('keeps single newlines inside a confirmation text as line breaks', () => {
    const blocks = parseMarkdown('需要你确认后才会执行：\n操作：执行命令 im +messages-send\n对象：用户 ou_example');
    expect(blocks).toHaveLength(1);
    const p = blocks[0];
    if (p.type !== 'p') throw new Error('p');
    expect(p.lines).toHaveLength(3);
  });
});

describe('tables, task lists, dividers and images', () => {
  it('parses GFM tables with alignment', () => {
    const blocks = parseMarkdown(['说明如下：', '| 项目 | 金额 | 备注 |', '| :--- | ---: | :---: |', '| 午饭 | 30 | **共同** |', '| 打车 | 20 | |', '', '结尾'].join('\n'));
    expect(blocks.map((b) => b.type)).toEqual(['p', 'table', 'p']);
    const t = blocks[1];
    if (t.type !== 'table') throw new Error('table');
    expect(t.header).toHaveLength(3);
    expect(t.align).toEqual(['left', 'right', 'center']);
    expect(t.rows).toHaveLength(2);
    expect(t.rows[0][2]).toEqual([{ type: 'strong', children: [{ type: 'text', text: '共同' }] }]);
    expect(t.rows[1][2]).toEqual([]);
  });

  it('pads short rows and keeps escaped pipes inside a cell', () => {
    const blocks = parseMarkdown('a | b\n--- | ---\nx \\| y');
    const t = blocks[0];
    if (t.type !== 'table') throw new Error('table');
    expect(t.rows[0][0]).toEqual([{ type: 'text', text: 'x | y' }]);
    expect(t.rows[0][1]).toEqual([]);
  });

  it('does not treat a plain line with a pipe as a table', () => {
    const blocks = parseMarkdown('选项 A | 选项 B');
    expect(blocks.map((b) => b.type)).toEqual(['p']);
  });

  it('parses task lists', () => {
    const blocks = parseMarkdown('- [x] 已完成\n- [ ] 待办\n- 普通');
    const l = blocks[0];
    if (l.type !== 'list') throw new Error('list');
    expect(l.items.map((i) => i.task)).toEqual([true, false, undefined]);
    expect(l.items[1].content).toEqual([{ type: 'text', text: '待办' }]);
  });

  it('renders dividers instead of dropping them', () => {
    const blocks = parseMarkdown('上\n\n---\n\n下');
    expect(blocks.map((b) => b.type)).toEqual(['p', 'hr', 'p']);
    expect(parseMarkdown('- - -').map((b) => b.type)).toEqual(['hr']);
  });

  it('only loads images from http(s) URLs', () => {
    expect(parseInline('![图](https://example.com/a.png)')).toEqual([{ type: 'image', src: 'https://example.com/a.png', alt: '图' }]);
    expect(parseInline('![坏图](javascript:alert(1))')).toEqual([{ type: 'text', text: '坏图' }]);
    expect(parseInline('![本地](data:image/png;base64,AAAA)')).toEqual([{ type: 'text', text: '本地' }]);
  });
});
