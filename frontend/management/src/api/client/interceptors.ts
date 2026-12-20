/**
 * axios 请求 / 响应拦截器
 *
 * 请求侧统一处理：token、请求追踪 ID、安全入口头、资源节点前缀、GET 时间戳。
 * 响应侧统一处理：标准信封解包、401 分流（登录页报错 / 节点令牌失效 / 超时被动注销）、
 * 错误信息组装。
 */
import type { AxiosError, AxiosInstance, AxiosResponse } from "axios";
import {
  getEntranceSegment,
  isLoginRoute,
  isSafeEntryEnabled,
} from "./entrance";
import {
  extractBackendMessage,
  generateRequestID,
  getServerRequestID,
  readStandardEnvelope,
  withRequestID,
} from "./envelope";
import { getLoginPath, getToken, setToken } from "./token";
import {
  nodePrefixFor,
  nodeUUIDFromUrl,
  resetActiveNodeIfMatches,
} from "./node";

export function installInterceptors(instance: AxiosInstance) {
  instance.interceptors.request.use((config) => {
    const token = getToken();
    if (token && config.requestOptions?.withToken !== false) {
      config.headers.Authorization = `Bearer ${token}`;
    }
    // 请求追踪：客户端生成 X-Request-ID（服务端已携带时由服务端透传覆盖）
    if (!config.headers["X-Request-ID"]) {
      config.headers["X-Request-ID"] = generateRequestID();
    }
    // 安全入口启用时统一携带随机路径段（1Panel 线格式：EntranceCode base64）。
    // 入口路径由用户在浏览器地址栏输入，此处从本地记忆 / 当前 URL 解析；
    // 后端中间件校验不一致直接 401 拦截。
    const entrance = getEntranceSegment();
    if (entrance) {
      config.headers.EntranceCode = btoa(entrance);
    }
    // 资源切换：选中受管节点时，资源域 URL 加 /node/<uuid> 前缀，
    // 由主节点反代网关转发到该节点（面板自身接口不在白名单内，恒定直连本机）
    const prefix = nodePrefixFor(config.url || "");
    if (prefix) {
      config.url = prefix + config.url;
    }
    if (config.method?.toUpperCase() === "GET") {
      if (config.requestOptions?.joinTime !== false) {
        config.params = { ...config.params, _t: Date.now() };
      }
    }
    if (config.data instanceof FormData) {
      config.headers["Content-Type"] = undefined;
    }
    // 显式要求 JSON：安全入口引导页等接口按内容协商返回，
    // 默认的 `Accept: */*`（fetch）会被后端判定为 HTML
    if (config.requestOptions?.jsonResponse) {
      config.headers.Accept = "application/json";
      config.headers["X-Requested-With"] = "XMLHttpRequest";
    }
    return config;
  });

  instance.interceptors.response.use(handleSuccess, handleError);
}

function handleSuccess(response: AxiosResponse) {
  // blob 请求返回完整 response（而非 response.data），
  // 以便 requestBlobWithHeaders 读取自定义响应头（如 X-GoPanel-Export-Source）。
  if (response.config.responseType === "blob") {
    return response as never;
  }
  const res = response.data;
  const standard = readStandardEnvelope(res);
  if (standard.matched) {
    if (standard.ok) {
      return standard.payload as never;
    }
    console.error("[GoPanel] 接口返回错误", res);
    return Promise.reject(new Error(String(standard.payload)));
  }
  return res as never;
}

async function handleError(error: AxiosError) {
  // 网络/HTTP 错误：控制台打印完整请求与响应详情，提示文案取 axios/后端原始信息
  console.error("[GoPanel] 请求失败", error, {
    url: error.config?.url,
    method: error.config?.method,
    status: error.response?.status,
    data: error.response?.data,
  });
  const status = error.response?.status;
  // 预期内的 404（安全入口引导页）：交给调用方解析响应体，不跳转、不报错
  if (error.config?.requestOptions?.expect404 && status === 404) {
    const res = error.response?.data;
    if (res && typeof res === "object" && "data" in res) {
      return (res as Record<string, unknown>).data as never;
    }
    return res as never;
  }
  if (status === 401) {
    // 节点反代链路（/node/<uuid>/...）的 401 来自目标节点的令牌鉴权，
    // 与本端会话无关：既不清 token 也不跳登录页——否则某个子节点令牌失效，
    // 正在操作其它节点的用户会被直接踢出去，看起来像「突然登录不上」。
    const nodeUUID = nodeUUIDFromUrl(error.config?.url || "");
    if (nodeUUID) {
      resetActiveNodeIfMatches(nodeUUID);
    } else {
      handleUnauthorized();
    }
  }
  // blob 错误体：导出/下载类接口报错时响应是 JSON 信封的 Blob，
  // 需解析出 message，否则只能显示 axios 通用文案（如 status code 404）
  const blobMsg = await blobErrorMessage(error.response?.data);
  // 追踪 ID 优先取服务端响应头回传值，其次信封体的 request_id
  const serverRid = getServerRequestID(error);
  const body = error.response?.data as { request_id?: string } | undefined;
  const bodyMsg = extractBackendMessage(error.response?.data);
  const msg = withRequestID(
    blobMsg || bodyMsg || error.message,
    serverRid || body?.request_id,
  );
  return Promise.reject(new Error(msg));
}

/** 从 Blob 形式的 JSON 错误信封中解析提示文案（非 JSON 返回 undefined） */
async function blobErrorMessage(data: unknown): Promise<string | undefined> {
  if (!(data instanceof Blob)) {
    return undefined;
  }
  try {
    const parsed = JSON.parse(await data.text()) as {
      message?: string;
      request_id?: string;
    };
    return parsed.message || undefined;
  } catch {
    return undefined;
  }
}

/**
 * 401 统一处理：区分「登录页自身报错」与「会话/令牌超时（被动注销）」。
 *
 * - 登录页自身接口的 401（账号密码错误 / 验证码错误 / 入口不匹配）：
 *   不跳转，由登录页展示后端错误文案。
 * - 会话/令牌超时（被动注销）：清除失效令牌后——
 *   安全入口启用且本地有入口记忆时回登录页（登录请求经拦截器携带
 *   EntranceCode 头，可直接重新登录）；仅当入口记忆缺失（可能已被重置，
 *   直接回登录页反而继续 401）时展示「安全入口拦截页」；
 *   未启用安全入口时回常规登录页（保留原跳转目标）。
 */
function handleUnauthorized() {
  const { hash } = window.location;
  const route = hash.replace(/^#/, "");
  if (isLoginRoute(route)) return;
  // 已处于错误/引导页（如安全入口拦截页）：不再重复跳转，避免死循环
  if (route.startsWith("/error/")) return;
  // 会话超时：失效令牌不再保留（否则跳转后仍会被 EntryGuard 放行进后台再次 401）
  setToken("");
  // 安全入口启用但本地没有入口记忆（新浏览器 / 记忆被清理 / 入口可能已重置）：
  // 回登录页也无法携带有效入口，展示拦截页引导重新通过入口地址进入
  if (isSafeEntryEnabled() && !getEntranceSegment()) {
    window.location.hash = "#/error/safe-entry";
    return;
  }
  const redirect = encodeURIComponent(route || "/dashboard/index");
  window.location.hash = `#${getLoginPath()}?redirect=${redirect}`;
}
