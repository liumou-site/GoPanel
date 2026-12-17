/** 侧边菜单 / 面包屑与菜单树之间的映射工具 */

import type { MenuProps } from "antd";
import { menuTree } from "@/router/menu";

export type MenuNode = (typeof menuTree)[number];

/** 菜单树 → antd Menu items（仅一级分组；二级菜单在内容区展示） */
export function toAntdItems(nodes: typeof menuTree): MenuProps["items"] {
  return nodes.map((node) => ({
    key: node.path,
    icon: node.icon,
    label: node.title,
  }));
}

/**
 * 按菜单树解析当前路径所属的顶级分组。
 * 路由前缀（如 /manager/*）与分组 path（如 /website）解耦，以 children 命中为准。
 */
export function findGroupByPath(pathname: string): MenuNode | undefined {
  const exact = menuTree.find(
    (n) => n.path === pathname || n.children?.some((c) => c.path === pathname),
  );
  if (exact) return exact;
  return menuTree.find((n) =>
    n.children?.some((c) => pathname.startsWith(`${c.path}/`)),
  );
}

/** 当前路径对应的顶级分组 key */
export function resolveActiveGroup(pathname: string): string {
  return findGroupByPath(pathname)?.path || menuTree[0]?.path || "/dashboard";
}

/** 顶级分组点击后要进入的路径：优先该分组首个二级菜单 */
export function resolveGroupEntryPath(groupPath: string): string {
  const group = menuTree.find((n) => n.path === groupPath);
  return (
    group?.children?.[0]?.path ||
    group?.path ||
    menuTree[0]?.children?.[0]?.path ||
    menuTree[0]?.path ||
    "/dashboard/index"
  );
}

/** 解析当前路径在所属分组中命中的二级菜单（优先精确匹配，其次最长路径前缀） */
export function resolveActiveChildPath(
  pathname: string,
  group?: MenuNode,
): string | undefined {
  if (!group?.children) return undefined;
  const exact = group.children.find((c) => c.path === pathname);
  if (exact) return exact.path;
  let matched: MenuNode | undefined;
  for (const child of group.children) {
    if (
      pathname.startsWith(`${child.path}/`) &&
      (!matched || child.path.length > matched.path.length)
    ) {
      matched = child;
    }
  }
  return matched?.path;
}

/** 当前路径对应的面包屑（分组标题 + 子项标题） */
export function resolveCrumbs(pathname: string): string[] {
  const group = findGroupByPath(pathname);
  if (!group) return [];
  const activeChild = resolveActiveChildPath(pathname, group);
  const child = group.children?.find((c) => c.path === activeChild);
  return [group.title, child?.title].filter(Boolean) as string[];
}
