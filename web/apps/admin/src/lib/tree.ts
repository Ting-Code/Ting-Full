interface Node {
  id: string;
  children: Node[];
}

/** antd 表格遇到空 children 也会画展开箭头，叶子节点去掉 children */
export function toTableTree<T extends Node>(nodes: T[]): T[] {
  return nodes.map((node) => ({
    ...node,
    children: node.children.length ? toTableTree(node.children as T[]) : undefined,
  }));
}

export function collectIds(nodes: Node[]): string[] {
  return nodes.flatMap((node) => [node.id, ...collectIds(node.children)]);
}

/** 建父子索引，勾选菜单时做「选中带上下级、取消带下级」的联动 */
export function indexTree(nodes: Node[]) {
  const parentOf = new Map<string, string>();
  const childrenOf = new Map<string, string[]>();
  const walk = (list: Node[], parentId?: string) => {
    for (const node of list) {
      if (parentId) {
        parentOf.set(node.id, parentId);
      }
      childrenOf.set(
        node.id,
        node.children.map((child) => child.id),
      );
      walk(node.children, node.id);
    }
  };
  walk(nodes);

  const descendants = (id: string): string[] =>
    (childrenOf.get(id) ?? []).flatMap((child) => [child, ...descendants(child)]);
  const ancestors = (id: string): string[] => {
    const result: string[] = [];
    let current = parentOf.get(id);
    while (current) {
      result.push(current);
      current = parentOf.get(current);
    }
    return result;
  };
  return { descendants, ancestors };
}
