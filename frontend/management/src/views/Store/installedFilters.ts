/**
 * 已安装应用列表的筛选项与排序映射（单一取值来源）。
 *
 * 取值与后端 `InstalledQueryRequest` 字段一一对应：分类 / 类型 / 作者 / 运行状态
 * 为精确匹配，排序空串 = 安装时间倒序。新增筛选项只改这里 + 工具栏渲染。
 */

/** 全部分类的哨兵值（antd Select 不支持空字符串选项，与 useStore 保持一致） */
export const INSTALLED_ALL_CATEGORY = "__all_category__";

/** 全部类型的哨兵值 */
export const INSTALLED_ALL_TYPE = "__all_type__";

/** 全部作者的哨兵值 */
export const INSTALLED_ALL_AUTHOR = "__all_author__";

/** 全部运行状态的哨兵值 */
export const INSTALLED_ALL_RUN_STATE = "__all_run_state__";

/** 默认排序（安装时间倒序，历史默认顺序） */
export const INSTALLED_SORT_DEFAULT = "__installed_default__";

/** 按安装时间倒序（与默认一致，单列出来让用户选得明白） */
export const INSTALLED_SORT_INSTALLED = "installed";

/** 按应用名升序 */
export const INSTALLED_SORT_NAME = "name";

/** 可升级的排在最前 */
export const INSTALLED_SORT_UPGRADED = "upgraded";

/** 排序选项（下拉展示顺序） */
export const INSTALLED_SORT_OPTIONS = [
  { value: INSTALLED_SORT_DEFAULT, label: "最近安装" },
  { value: INSTALLED_SORT_NAME, label: "按名称" },
  { value: INSTALLED_SORT_UPGRADED, label: "可升级优先" },
] as const;

/** 安装类型选项（与后端 type 列的取值一致） */
export const INSTALLED_TYPE_OPTIONS = [
  { value: "docker", label: "容器应用" },
  { value: "binary", label: "二进制应用" },
  { value: "package", label: "原生包应用" },
] as const;

/**
 * 运行状态选项。docker 应用探测出的 starting / unhealthy 在后端归入
 * 「运行中」组（有容器在跑但还没好），所以这里不需要单列。
 */
export const INSTALLED_RUN_STATE_OPTIONS = [
  { value: "running", label: "运行中" },
  { value: "stopped", label: "已停止" },
  { value: "failed", label: "失败" },
  { value: "missing", label: "缺失" },
  { value: "unknown", label: "未知" },
] as const;

/** 前端排序值 → 后端 sort 查询参数（默认排序不传参，走后端安装时间倒序） */
export function toInstalledSortParam(sort: string): string {
  return sort === INSTALLED_SORT_DEFAULT ? "" : sort;
}

/** 已安装列表的筛选状态（初值集中在这里，避免散落在组件里） */
export interface InstalledFilters {
  keyword: string;
  category: string;
  appType: string;
  author: string;
  runState: string;
  upgradableOnly: boolean;
  sort: string;
}

export const INSTALLED_FILTERS_INIT: InstalledFilters = {
  keyword: "",
  category: INSTALLED_ALL_CATEGORY,
  appType: INSTALLED_ALL_TYPE,
  author: INSTALLED_ALL_AUTHOR,
  runState: INSTALLED_ALL_RUN_STATE,
  upgradableOnly: false,
  sort: INSTALLED_SORT_DEFAULT,
};

/** 判定筛选状态是否全为默认（决定空态文案与「清空筛选」是否可用） */
export function isInstalledFiltersDefault(filters: InstalledFilters): boolean {
  return (
    filters.keyword.trim() === "" &&
    filters.category === INSTALLED_ALL_CATEGORY &&
    filters.appType === INSTALLED_ALL_TYPE &&
    filters.author === INSTALLED_ALL_AUTHOR &&
    filters.runState === INSTALLED_ALL_RUN_STATE &&
    !filters.upgradableOnly &&
    filters.sort === INSTALLED_SORT_DEFAULT
  );
}
