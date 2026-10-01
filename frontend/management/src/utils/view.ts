/**
 * 后端「视图」响应归一化
 *
 * 模板渲染移除后，历史 handler 的 `渲染模板 + 表单回显` 语义统一映射为 JSON：
 *   - 列表/详情页：`data` = 原模板全部变量（ctx.Stored()）
 *   - 表单页：`data` = 原模板变量 + `form`（原 ctx.Stored() 与表单数据）
 *   - 写操作成功：`data` = `{ reload: true, url }`（原 302 回列表页）
 *   - 需跳转页面：`data` = `{ redirect: url }`（未登录 / 未安装等）
 *
 * 本模块把上述几种形态归一化，调用方无需再关心后端返回的是哪一种。
 */

/** 后端「视图」响应数据（键名与后端 ctx.Set 的字面量一致） */
export interface ViewData {
  /** 表单数据（仅表单页返回；列表页无此键） */
  form?: Record<string, unknown>;
  /** 写操作成功标记（原 302 语义） */
  reload?: boolean;
  /** 写操作成功后应回到的前端路由 */
  url?: string;
  /** 需要前端跳转的地址（未登录 / 未安装等场景） */
  redirect?: string;
  [
    extra: string
  ]: unknown; /** 后端返回的其他实体字段（列表/详情页的全部变量） */
}

/** 读取表单数据（无 form 时回退到 data 内的实体键） */
export function pickForm<T>(
  res: ViewData | undefined | null,
  ...fallbackKeys: string[]
): T | undefined {
  if (!res) return undefined;
  if (res.form && typeof res.form === "object") {
    return res.form as T;
  }
  for (const key of fallbackKeys) {
    const v = res[key];
    if (v && typeof v === "object") {
      return v as T;
    }
  }
  return undefined;
}

/** 是否为「写操作成功」响应（原 302 语义） */
export function isReload(res: unknown): boolean {
  return !!res && typeof res === "object" && (res as ViewData).reload === true;
}

/** 读取写操作成功后应回到的前端路由 */
export function reloadURL(res: unknown, fallback: string): string {
  const url = (res as ViewData | undefined)?.url;
  return url && typeof url === "string" ? url : fallback;
}
