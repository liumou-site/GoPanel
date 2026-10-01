/**
 * 安全入口（随机登录路径）解析
 *
 * 后端启用安全入口后不下发入口段，前端只能从「本地记忆的登录路径」或
 * 「当前 URL hash」里解析；解析结果由请求拦截器写入 EntranceCode 头。
 */
import { getLoginPath } from "./token";

/**
 * 从登录页路径中提取安全入口段（如 /x7k2m9qd/login → x7k2m9qd）。
 * 已知前端路由段（login / setup 等）不作为入口段。
 */
function entranceSegmentFromPath(path: string): string {
  const seg = (path || "").split("/").filter(Boolean)[0] || "";
  if (!seg || seg === "login" || seg === "setup") return "";
  return seg;
}

/**
 * 当前安全入口段：本地记忆（登录成功后写入）优先，其次当前 URL hash，
 * 最后兜底从 pathname 解析。
 *
 * 首次访问 `#/<入口>/login` 时本地尚无记忆，需从 URL 解析以便登录请求携带。
 * 未启用安全入口或地址不含入口段时返回空串。
 *
 * 兜底解析 pathname 的原因：后端 `-se` 打印与用户手输可能出现 history 风格
 * 地址（`/<入口>/login`，不带 `#`）。此时浏览器 hash 为空，HashRouter 拿不到入口，
 * 但服务端 RewritePath 已放行该路径，前端应从 pathname 解析出口段，避免登录接口
 * 被 EntranceGuard 以「安全入口路径无效」拦截。
 */
export function getEntranceSegment(): string {
  const cached = entranceSegmentFromPath(getLoginPath());
  if (cached) return cached;
  try {
    const route = window.location.hash.replace(/^#/, "");
    const segs = route.split("/").filter(Boolean);
    if (segs.length >= 2 && segs[segs.length - 1] === "login") {
      return entranceSegmentFromPath(`/${segs[segs.length - 2]}/login`);
    }
    // 兜底：history 风格地址（不带 #）从 pathname 解析
    const pathSegs = window.location.pathname.split("/").filter(Boolean);
    if (pathSegs.length >= 2 && pathSegs[pathSegs.length - 1] === "login") {
      return entranceSegmentFromPath(`/${pathSegs[pathSegs.length - 2]}/login`);
    }
  } catch {
    // ignore
  }
  return "";
}

/** 判定当前 hash 路由是否已是登录页（含安全入口随机路径形式） */
export function isLoginRoute(route: string): boolean {
  return route === "/login" || /^\/[a-z0-9]{6,32}\/login$/.test(route);
}

/**
 * 安全入口启用状态标记（模块级）
 *
 * 由入口状态查询（context/auth/entry.ts）写入，安全入口管理页开关时同步更新；
 * 拦截器在 401 超时（被动注销）时据此决定「展示安全入口拦截页」还是「回常规登录页」。
 */
let safeEntryEnabledFlag = false;

/** 写入安全入口启用状态（入口状态查询 / 安全入口管理页开关时调用） */
export function setSafeEntryEnabledFlag(enabled: boolean) {
  safeEntryEnabledFlag = enabled;
}

/** 当前是否已启用安全入口（无状态查询结果时视为未启用） */
export function isSafeEntryEnabled(): boolean {
  return safeEntryEnabledFlag;
}
