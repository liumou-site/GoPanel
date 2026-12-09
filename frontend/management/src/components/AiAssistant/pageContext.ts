/** AI 助手的「当前页面」上下文：把路径解析成菜单面包屑，便于助手理解「这个站点」。 */
import { resolveCrumbs } from "@/components/AppLayout/nav";
import type { AiContextItem } from "@/types/ai";

/** 当前页面对应的菜单路径，便于助手理解「这个站点 / 这台机器」指的是哪里。 */
export function buildPageContext(pathname: string): AiContextItem {
  const crumbs = resolveCrumbs(pathname);
  return {
    kind: "page",
    label: "当前页面",
    content:
      crumbs.length > 0 ? `${crumbs.join(" / ")}（${pathname}）` : pathname,
  };
}
