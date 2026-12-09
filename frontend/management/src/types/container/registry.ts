/** Docker 镜像仓库管理类型 */

/** 仓库网络访问检测状态 */
export type RegistryNetworkStatus = "success" | "fail" | "unknown";

/** 仓库登录认证检测状态；匿名仓库为 not_required */
export type RegistryAuthStatus =
  "success" | "fail" | "not_required" | "unknown";

/** 镜像仓库列表条目（后端不回传密码，has_auth 标识是否已配置凭据） */
export interface DockerRegistryItem {
  /** 主键 */
  id: number;
  /** 名称（唯一） */
  name: string;
  /** 仓库地址（host[:port]，不含协议与路径） */
  url: string;
  /** 协议 */
  protocol: "https" | "http";
  /** 是否启用认证 */
  auth: boolean;
  /** 用户名 */
  username: string;
  /** 是否已配置密码 */
  has_auth: boolean;
  /** 网络访问状态 */
  network_status: RegistryNetworkStatus;
  /** 网络访问检测说明 */
  network_message: string;
  /** 登录认证状态 */
  auth_status: RegistryAuthStatus;
  /** 登录认证检测说明 */
  auth_message: string;
  /** 创建时间（Unix 秒） */
  created: number;
  /** 更新时间（Unix 秒） */
  updated: number;
  /** 绑定的 Docker 兼容引擎端点；空数组表示仅默认引擎 */
  engines: string[];
}

/** 镜像仓库分页列表 */
export interface DockerRegistryPage {
  list: DockerRegistryItem[];
  total: number;
  page: number;
  size: number;
}

/** 新增 / 编辑镜像仓库入参 */
export interface DockerRegistryInput {
  /** 名称（唯一） */
  name: string;
  /** 仓库地址 host[:port]；可带 http(s):// 前缀，后端保存时剥离 */
  url: string;
  /** 协议；留空时后端由地址前缀推断，缺省 https */
  protocol?: "" | "https" | "http";
  /** 是否启用认证 */
  auth: boolean;
  /** 用户名（auth 启用时必填） */
  username?: string;
  /** 密码；新增时 auth 启用必填，编辑留空表示保持不变 */
  password?: string;
  /** 绑定的 Docker 兼容引擎端点；留空表示仅默认引擎 */
  engines?: string[];
}

/** 连接测试入参：编辑场景带 id，密码留空时后端复用已保存凭据 */
export interface DockerRegistryTestInput extends DockerRegistryInput {
  id?: number;
  /** 只测试指定引擎端点；留空测试表单绑定的全部引擎 */
  endpoint?: string;
}

/** 未保存仓库配置的连接测试结果 */
export interface DockerRegistryTestResult {
  /** 网络访问状态 */
  network_status: RegistryNetworkStatus;
  /** 网络访问说明 */
  network_message: string;
  /** 登录认证状态 */
  auth_status: RegistryAuthStatus;
  /** 登录认证说明 */
  auth_message: string;
}

/** 下行数据：镜像仓库凭据后台定时检测设置 */
export interface DockerRegistryCheckSettings {
  /** 是否启用后台定时检测 */
  enabled: boolean;
  /** 检测周期（分钟，5~1440） */
  interval_minutes: number;
  /** 最近一次修改时间（Unix 秒） */
  updated_at?: number;
}
