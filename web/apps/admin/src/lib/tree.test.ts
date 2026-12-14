import { describe, expect, it } from 'vitest';
import { collectIds, indexTree, toTableTree } from './tree';

const tree = [
  {
    id: '100',
    children: [
      { id: '101', children: [{ id: '1011', children: [] }] },
      { id: '102', children: [] },
    ],
  },
  { id: '200', children: [] },
];

describe('toTableTree', () => {
  it('叶子节点去掉空 children，避免出现展开箭头', () => {
    const result = toTableTree(tree);

    expect(result[1].children).toBeUndefined();
    expect(result[0].children?.[1].children).toBeUndefined();
    expect(result[0].children?.[0].children?.[0].id).toBe('1011');
  });
});

describe('collectIds', () => {
  it('按先序收集所有编号', () => {
    expect(collectIds(tree)).toEqual(['100', '101', '1011', '102', '200']);
  });
});

describe('indexTree', () => {
  const { descendants, ancestors } = indexTree(tree);

  it('下级包含所有层级', () => {
    expect(descendants('100')).toEqual(['101', '1011', '102']);
    expect(descendants('1011')).toEqual([]);
  });

  it('上级从近到远', () => {
    expect(ancestors('1011')).toEqual(['101', '100']);
    expect(ancestors('200')).toEqual([]);
  });
});
