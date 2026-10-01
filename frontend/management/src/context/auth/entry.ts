/**
 * 安全入口 / 安装状态的查询与解析
 *
 * 后端**不会下发**随机入口路径（未登录接口暴露入口会使安全入口失效），
 * 入口路径只能由用户从地址栏输入，这里把本地记忆 / 当前 URL 解析出的结果
 * 连同安装状态、数据库连接状态一起整理成 AuthContext 需要的结构。
 */
import { getAuthEntry } from "@/api/auth";
import { reportError } from "@/utils/error";
import {
  getEntranceSegment,
  probeBackend,
  setSafeEntryEnabledFlag,
} from "@/api/client";

/** 未启用安全入口时登录页的常规路径 */
export const DEFAULT_LOGIN_PATH = "/login";

/** 安装向导（引导页）默认路径，后端未下发时兜底；前端为 hash 路由 */
export const DEFAULT_SETUP_PATH = "/setup";

/** 入口状态查询结果（已归一化为页面直接可用的形态） */
export interface EntryState {
  safeEntryEnabled: boolean; /** 安全入口是否启用 */
  loginPath: string; /** 当前登录页完整路径 */
  installed: boolean; /** 系统是否已完成初始化安装 */
  setupPath: string; /** 安装向导引导页路径 */
  dbType: string; /** 已连接的数据库类型 */
  dbDatabase: string; /** 已连接的数据库名（SQLite 为文件路径） */
}

/** 入口接口异常时的兜底状态：按「已初始化 + 未启用安全入口」处理，保证常规路径可用 */
export const FALLBACK_ENTRY_STATE: EntryState = {
  safeEntryEnabled: false,
  loginPath: DEFAULT_LOGIN_PATH,
  installed: true,
  setupPath: DEFAULT_SETUP_PATH,
  dbType: "",
  dbDatabase: "",
};

/** 查询入口状态；返回兜底状态与后端不可达时的排查指引 */
export async function fetchEntryState(): Promise<{
  state: EntryState; /** 归一化后的入口状态 */
  backendHint: string; /** 后端不可达时的排查指引（可达时为空串） */
}> {
  try {
    const entry = await getAuthEntry();
    const state = resolveEntryState(entry);
    // 同步模块级「安全入口启用」标记：拦截器 401 超时跳转据此区分
    // 「展示安全入口拦截页」与「回常规登录页」
    setSafeEntryEnabledFlag(state.safeEntryEnabled);
    return { state, backendHint: "" };
  } catch (err) {
    // 查询失败时仍走常规路径：若实际未初始化，后端 /login 仍会 302 到安装向导
    reportError(err, "获取入口状态失败");
    // 入口状态未知按「未启用安全入口」处理（回常规登录页，不做拦截页跳转）
    setSafeEntryEnabledFlag(false);
    // 进一步区分「接口报错」与「后端根本没起来」：后者会以 HTML 兜底页返回 200，
    // 不探测的话前端只会停在加载态，用户看不到任何有用信息
    const probe = await probeBackend();
    return {
      state: FALLBACK_ENTRY_STATE,
      backendHint: probe.ok ? "" : probe.hint || "",
    };
  }
}

/** 归一化 /auth/entry 响应 */
export function resolveEntryState(entry: {
  enabled?: boolean; /** 安全入口是否启用 */
  setupPath?: string; /** 安装向导路径 */
  installed?: boolean; /** 系统是否已初始化 */
  dbType?: string; /** 数据库类型 */
  dbDatabase?: string; /** 数据库名 */
}): EntryState {
  const safeEntryEnabled = !!entry.enabled;
  let loginPath = DEFAULT_LOGIN_PATH;
  // 入口启用时从当前 URL / 本地记忆解析随机路径：用户输入完整地址
  // （#/<入口>/login）后把入口路径记忆下来，供路由跳转、登出跳转与 401 回跳使用
  if (safeEntryEnabled) {
    const seg = getEntranceSegment();
    if (seg) loginPath = `/${seg}/login`;
  }
  return {
    safeEntryEnabled,
    loginPath,
    installed: entry.installed !== false,
    setupPath: entry.setupPath || DEFAULT_SETUP_PATH,
    dbType: entry.dbType || "",
    dbDatabase: entry.dbDatabase || "",
  };
}
