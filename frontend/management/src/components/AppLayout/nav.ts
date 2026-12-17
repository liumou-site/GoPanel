/** 侧边菜单 / 面包屑与菜单树之间的映射工具 */

import type { MenuProps } from "antd";
import { menuTree } from "@/router/menu";

export type MenuNode = (typeof menuTree)[number];

/** 菜单树 → antd Menu items（两级：分组 + 子项） */
export function toAntdItems(nodes: typeof menuTree): MenuProps["items"] {
  return nodes.map((node) => {
    if (node.children) {
      return {
        key: node.path,
        icon: node.icon,
        label: node.title,
        children: node.children.map((child) => ({
          key: child.path,
          icon: child.icon,
          label: child.title,
        })),
      };
    }
    return { key: node.path, icon: node.icon, label: node.title };
  });
}

/**
 * 按菜单树解析当前路径所属的顶级分组。
 * 路由前缀（如 /manager/*）与分组 path（如 /website）解耦，以 children 命中为准。
 */
export function findGroupByPath(pathname: string): MenuNode | undefined {
  return menuTree.find(
    (n) => n.path === pathname || n.children?.some((c) => c.path === pathname),
  );
}

/** 当前路径对应的顶级分组 key */
export function resolveActiveGroup(pathname: string): string {
  return findGroupByPath(pathname)?.path || menuTree[0]?.path || "/dashboard";
}

/** 当前路径对应的面包屑（分组标题 + 子项标题） */
export function resolveCrumbs(pathname: string): string[] {
  const group = findGroupByPath(pathname);
  if (!group) return [];
  const child = group.children?.find((c) => c.path === pathname);
  return [group.title, child?.title].filter(Boolean) as string[];
}
