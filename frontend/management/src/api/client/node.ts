/**
 * 当前节点（资源切换上下文）
 *
 * 多主机节点落地后，「在资源管理页切换节点看该节点的资源」靠这一层实现：
 *   选中非本机节点 → 资源域请求的 URL 自动加上 /node/<uuid> 前缀
 *   → 主节点反代网关把请求转发到该节点的 /api/agent/<原路径>
 *
 * 为什么放在 api 层而不是组件层：资源域模块（代理/Docker/文件/…）各自
 * 直接调用 request({url})，分散改动 13 个模块既啰嗦又容易漏；前缀改写
 * 集中在这里，业务代码零改动，新增资源域只要加进白名单。
 *
 * 白名单必须与后端 server/routes_agent.go 的 registerAgentResources 保持一致：
 * 前端加了而后端没挂 → 404；后端挂了前端没加 → 切了节点还是看本机，静默错。
 *
 * WebSocket：浏览器 WS 无法携带 Authorization 头且绕开 request() 拦截器，
 * 故 WS 地址在业务侧用 nodeScopedWsUrl 显式拼节点前缀（形如
 * /node/<uuid>/system/metrics_stream）。主节点网关把 Upgrade 透传到子节点
 * agent 并附加 X-Node-Token（见 service/nodegateway），票据仍由目标节点
 * 签发与核销，不跨节点流转。
 */

/** 持久化键（刷新页面后保持当前节点选择） */
const STORAGE_KEY = "gopanel-active-node";

/**
 * 综合视图的虚拟节点 UUID：选中它表示「本机 + 所有受管节点」。
 * 该值不加 URL 前缀（nodePrefixFor 返回空），资源页自行做跨节点聚合。
 */
export const ALL_NODES = "*";

/** 当前选中的受管节点 */
export interface ActiveNode {
  /** 节点 UUID */
  uuid: string;
  /** 节点名称（仅用于展示） */
  name: string;
}

/**
 * 资源域 URL 前缀白名单。
 *
 * 只有这些前缀的请求会被改写为「经主节点反代到目标节点」；
 * 认证 / 用户 / 升级 / 设置 / 节点管理 / 本机接入等面板自身接口恒定直连本机，
 * 避免「切了节点就连不上面板了」。
 */
const RESOURCE_PREFIXES = [
  // 首页资源统计（/dashboard/summary）：切到受管节点后展示该节点的资源规模，
  // 与首页宿主机性能面板（/system/*）口径一致
  "/dashboard",
  "/proxy",
  "/upstream",
  "/certificate",
  "/dnsaccount",
  "/manager/dns",
  "/manager/container",
  "/manager/file",
  "/manager/services",
  "/manager/database",
  "/firewall",
  // WAF：规则/引擎/CRS 都落在这台机器的 nginx 与 data/waf，属于机器资源域
  "/waf",
  "/port",
  "/cron",
  "/route",
  // SSH / 应用商店 / 任务中心：主节点代管理——数据取节点的，操作在节点上执行
  "/ssh",
  "/store",
  "/tasks",
  // 系统运行信息（环境 / 实时指标 / 概览 / 监听端口）：仪表盘的性能面板据此跟着节点走。
  // 实时指标 WS（/system/metrics_stream）同样可经反代隧道，见 nodeScopedWsUrl。
  "/system",
  // 配置文件在线编辑（列表 / 读取 / 保存 / 服务重载）：切到节点后编辑的就是
  // 该节点的 nginx/openresty/caddy 配置，保存与重载实时落在节点上（修改即下发）。
  // 只放行文件编辑三端点；面板配置库同步（/config-sync/scan、import_local、
  // export_local）属面板自身域，保持直连本机。
  "/config-sync/files",
  "/config-sync/file",
  "/config-sync/reload",
];

let active: ActiveNode | null = readStored();

/** 读取持久化的当前节点 */
function readStored(): ActiveNode | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<ActiveNode>;
    if (!parsed || typeof parsed.uuid !== "string" || parsed.uuid === "") {
      return null;
    }
    return { uuid: parsed.uuid, name: parsed.name || parsed.uuid };
  } catch {
    // 隐私模式 / 数据被改坏：回退「本机」，不阻断面板使用
    return null;
  }
}

/** 当前选中的节点；null 表示本机 */
export function getActiveNode(): ActiveNode | null {
  return active;
}

/** 是否处于「综合视图」（全部节点） */
export function isAllNodes(): boolean {
  return active?.uuid === ALL_NODES;
}

/** 切换当前节点；传 null 表示回到本机 */
export function setActiveNode(node: ActiveNode | null) {
  active = node && node.uuid ? node : null;
  try {
    if (active) {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(active));
    } else {
      localStorage.removeItem(STORAGE_KEY);
    }
  } catch {
    // 存储不可用只影响下次刷新，不影响本次会话
  }
}

/** 判断 URL 是否属于可切换节点的资源域（相对路径，形如 /proxy/sites） */
export function isNodeScopedURL(url: string): boolean {
  if (!url.startsWith("/")) return false;
  return RESOURCE_PREFIXES.some(
    (prefix) => url === prefix || url.startsWith(prefix + "/"),
  );
}

/**
 * 为资源域 URL 计算节点前缀。
 * 返回空串表示「不需要改写」（本机节点，或该 URL 不属于资源域）。
 */
export function nodePrefixFor(url: string): string {
  // 综合视图不改写 URL：资源页自行按节点并行拉取并合并
  if (!active || !active.uuid || active.uuid === ALL_NODES) return "";
  if (!isNodeScopedURL(url)) return "";
  return `/node/${active.uuid}`;
}

/**
 * 当前节点被判定失效（反代 401）时广播的事件名。
 *
 * 为什么用事件而不是直接把 NodeContext 拉进来：api 层不能依赖 React 上下文
 * （拦截器在模块加载时就装配好了），广播让状态源自己决定怎么复位。
 */
export const ACTIVE_NODE_RESET_EVENT = "gopanel:active-node-reset";

/**
 * 从已被改写为 `/node/<uuid>/...` 的请求 URL 中取出节点 UUID。
 * 非节点反代链路返回空串——调用方据此区分「节点令牌问题」与「会话失效」。
 */
export function nodeUUIDFromUrl(url: string): string {
  const matched = /^\/node\/([^/]+)/.exec(url || "");
  return matched ? matched[1] : "";
}

/**
 * 受管节点失效时回退本机：仅当它仍是当前选中节点时才复位并广播。
 *
 * 返回是否真的复位过。节点反代返回 401 说明该节点的接入令牌已失效/未接入，
 * 继续把资源请求打到它只会连环 401，回退本机是唯一可用的降级路径。
 */
export function resetActiveNodeIfMatches(uuid: string): boolean {
  if (!uuid || !active || active.uuid !== uuid) return false;
  setActiveNode(null);
  try {
    window.dispatchEvent(
      new CustomEvent(ACTIVE_NODE_RESET_EVENT, { detail: { uuid } }),
    );
  } catch {
    // 非浏览器环境（单测/SSR）：只清状态，广播失败不影响请求降级
  }
  return true;
}

/**
 * 为 WebSocket 路径计算节点前缀（与 REST 拦截器同源）。
 *
 * 浏览器 WebSocket 无法携带 Authorization 头、也绕开了 request() 拦截器，
 * 因此各资源 WS 流（实时指标 / Docker 日志 / Docker 终端）必须在业务侧
 * 显式拼节点前缀。选中远程节点时返回 /node/<uuid>，本机或非资源域返回空串。
 */
export function wsNodePrefix(path: string): string {
  // 实时流只能属于某一台具体机器：综合视图下按本机推流
  if (!active || !active.uuid || active.uuid === ALL_NODES) return "";
  return isNodeScopedURL(path) ? `/node/${active.uuid}` : "";
}

/**
 * 生成资源流 WebSocket 地址：显式 nodeUuid 优先（监控抽屉查看任意节点），
 * 否则跟随当前选中节点（见 wsNodePrefix）。
 */
export function streamWsUrl(path: string, nodeUuid = ""): string {
  const proto = location.protocol === "https:" ? "wss" : "ws";
  const base = import.meta.env.BASE_URL || "/";
  const prefix = nodeUuid ? `/node/${nodeUuid}` : wsNodePrefix(path);
  return `${proto}://${location.host}${base}api${prefix}${path}`;
}

/**
 * 生成 WebSocket 地址（含安全入口前缀与节点前缀），供各资源 WS 流复用。
 *
 * 例：本机 → ws://host/api/system/metrics_stream?ticket=…
 *     远程 → ws://host/api/node/<uuid>/system/metrics_stream?ticket=…
 * 后者由主节点网关把 Upgrade 透传到子节点 agent（自动附加 X-Node-Token）。
 */
export function nodeScopedWsUrl(path: string): string {
  const proto = location.protocol === "https:" ? "wss" : "ws";
  const base = import.meta.env.BASE_URL || "/";
  return `${proto}://${location.host}${base}api${wsNodePrefix(path)}${path}`;
}
