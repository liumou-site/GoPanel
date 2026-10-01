/**
 * 目录树构造：把「当前已加载的目录列表」转为 TreeSelect 可用的树节点。
 *
 * 说明：文件管理器是「按需加载」的（大目录不一次性展开），
 * 因此这里只把已知的同级目录 + 当前路径作为候选，不强求完整目录树；
 * 用户也可以直接在输入框里手写路径。
 */

/** TreeSelect 节点（title 供搜索匹配） */
export interface TreeSelectNode {
  value: string; /** 节点路径值 */
  title: string; /** 节点显示名称（供搜索匹配） */
  children?: TreeSelectNode[]; /** 子节点列表（可选） */
}

/** 由目录浏览结果构造候选树（含祖先链，便于回跳到上层目录） */
export function buildDirOptions(
  currentPath: string,
  dirNames: string[],
): TreeSelectNode[] {
  const segments = currentPath ? currentPath.split("/") : [];
  const chain: TreeSelectNode[] = [];
  let acc = "";
  for (const segment of segments) {
    acc = acc ? `${acc}/${segment}` : segment;
    chain.push({ value: acc, title: `${segment}/` });
  }
  // 根节点
  const root: TreeSelectNode = { value: "", title: "/（根目录）" };
  const children = dirNames.map((name) => ({
    value: currentPath ? `${currentPath}/${name}` : name,
    title: `${name}/`,
  }));
  if (children.length > 0) root.children = children;
  const result: TreeSelectNode[] = [root];
  if (chain.length > 0) {
    // 把祖先链串成一层层子节点，形成「/ → a → a/b」的可选路径
    for (let i = chain.length - 1; i > 0; i--) {
      chain[i - 1].children = [chain[i]];
    }
    result.push(chain[0]);
  }
  return result;
}
