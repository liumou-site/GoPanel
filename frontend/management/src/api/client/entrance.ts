/**
 * 安全入口（随机登录路径）解析
 *
 * 后端启用安全入口后不下发入口段，前端只能从「本地记忆的登录路径」或
 * 「当前 URL hash」里解析；解析结果由请求拦截器写入 EntranceCode 头。
 */
import { getLoginPath, setLoginPath } from "./token";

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
  // 当前 URL 优先：入口被重置（-sr / 管理页）或面板重装后入口可能已变化，
  // 用户正在访问的 URL 才是权威来源——本地缓存的旧入口若优先命中，
  // 请求会携带过期 EntranceCode 而被后端 401（表现为验证码等前置接口
  // 「安全入口路径无效」）。URL 命中后回写缓存，保证后续站内请求、
  // 登出回跳与 401 被动注销跳转都使用同一（新）入口。
  try {
    const route = window.location.hash.replace(/^#/, "");
    const segs = route.split("/").filter(Boolean);
    if (segs.length >= 2 && segs[segs.length - 1] === "login") {
      const seg = entranceSegmentFromPath(`/${segs[segs.length - 2]}/login`);
      if (seg) return rememberEntrance(seg);
    }
    // 兜底：history 风格地址（不带 #）从 pathname 解析
    const pathSegs = window.location.pathname.split("/").filter(Boolean);
    if (pathSegs.length >= 2 && pathSegs[pathSegs.length - 1] === "login") {
      const seg = entranceSegmentFromPath(
        `/${pathSegs[pathSegs.length - 2]}/login`,
      );
      if (seg) return rememberEntrance(seg);
    }
  } catch {
    // ignore
  }
  // URL 无入口段（SPA 站内导航 hash 不含入口属正常）：回退本地记忆
  return entranceSegmentFromPath(getLoginPath());
}

/** 把 URL 解析出的入口段写回本地缓存（与旧值一致时跳过，避免无谓写入） */
function rememberEntrance(seg: string): string {
  try {
    if (entranceSegmentFromPath(getLoginPath()) !== seg) {
      setLoginPath(`/${seg}/login`);
    }
  } catch {
    // ignore：缓存写失败不影响本次请求（入口段已解析成功）
  }
  return seg;
}

/** 判定当前 hash 路由是否已是登录页（含安全入口随机路径形式）。
 *
 * ⚠️ 必须容忍 query 串：401 被动注销会把当前地址（含 ?redirect=...）拼到登录页
 * 后面，判定若只认「裸 /login」就会把已落在登录页的请求再包一层 redirect
 * 弹回去——并发请求各自 401 时 redirect 指数嵌套，登录成功后被送回的
 * 「目标」还是登录页自己，表现为「登录后不跳转，手动删 URL 参数才能进」。
 */
export function isLoginRoute(route: string): boolean {
  const path = (route || "").split("?")[0];
  return path === "/login" || /^\/[a-z0-9]{6,32}\/login$/.test(path);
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
