/** Docker 镜像仓库管理类型 */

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
  /** 最近检测状态 */
  status: "success" | "fail" | "unknown";
  /** 最近检测结果说明 */
  message: string;
  /** 创建时间（Unix 秒） */
  created: number;
  /** 更新时间（Unix 秒） */
  updated: number;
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
