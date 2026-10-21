/** 防火墙运行状态 */
import type { ListResult } from "@/types/common";

export interface FirewallStatus {
  /** 下行数据：后端实现标识 */
  backend: string;
  /** 下行数据：是否可用 */
  available: boolean;
  /** 下行数据：是否启用 */
  enabled: boolean;
  /** 下行数据：是否运行中 */
  running: boolean;
  /** 下行数据：版本号 */
  version: string;
  /** 下行数据：检测到的后端名 */
  detected: string;
  /** 下行数据：当前后端是否被支持 */
  supported: boolean;
  /** 下行数据：状态说明/错误信息 */
  message: string;
}

/** 执行环境 */
export interface FirewallEnvironment {
  /** 下行数据：主机名 */
  hostname: string;
  /** 下行数据：环境提示文案（仅在需要额外配置时给出） */
  hint: string;
}

/** 权限检测结果（能否读 / 改防火墙规则） */
export interface FirewallPermission {
  /** 下行数据：能否读取规则 */
  can_read: boolean;
  /** 下行数据：能否修改规则 */
  can_write: boolean;
  /** 下行数据：是否 root */
  is_root: boolean;
  /** 下行数据：有效用户 ID */
  euid: number;
  /** 下行数据：是否具备 CAP_NET_ADMIN */
  cap_net_admin: boolean;
  /** 下行数据：是否具备 CAP_SYS_ADMIN */
  cap_sys_admin: boolean;
  /** 下行数据：结论说明 */
  reason: string;
  /** 下行数据：如何补齐权限 */
  hint: string;
}

export interface FirewallStatusResult {
  /** 下行数据：防火墙状态 */
  status: FirewallStatus;
  /** 下行数据：执行环境 */
  environment: FirewallEnvironment;
  /** 下行数据：权限检测结果 */
  permission: FirewallPermission;
}

/** 统一的防火墙规则模型 */
export interface FirewallRule {
  /** 下行数据：规则ID */
  id: string;
  /** 下行数据：后端实现 */
  backend: string;
  /** 下行数据：区域 / 表链（firewalld 为区域名，iptables 为「表/链」如 filter/INPUT） */
  zone: string;
  /** 下行数据：动作 accept/drop/reject */
  action: string;
  /** 下行数据：方向 in/out */
  direction: string;
  /** 下行数据：协议 */
  protocol: string;
  /** 下行数据：端口/端口段 */
  port: string;
  /** 下行数据：来源地址 */
  source: string;
  /** 下行数据：目标地址 */
  dest: string;
  /** 下行数据：原始目标（iptables 的 -j：ACCEPT / DROP / 自定义链 / MASQUERADE 等） */
  target: string;
  /** 下行数据：备注 */
  remark: string;
  /** 下行数据：后端原始规则文本 */
  raw: string;
  /** 下行数据：是否持久化（重启后生效） */
  permanent: boolean;
  /** 下行数据：生效状态 active（已生效）/ configured（已配置未生效） */
  status: string;
  /** 下行数据：生效状态说明 */
  status_note: string;
  /** 下行数据：所属节点 UUID（综合视图聚合时前端回填，空表示本机） */
  node_uuid?: string;
  /** 下行数据：所属节点名称（综合视图聚合时前端回填，空表示本机） */
  node_name?: string;
}

/** 规则列表响应（分页 + Docker 过滤计数） */
export type FirewallRuleListResult = ListResult<FirewallRule> & {
  /** 下行数据：被剔除的 Docker 自动规则条数 */
  docker_filtered?: number;
};

/** 规则体检问题级别 */
export type FirewallIssueLevel = "warning" | "info";

/** 规则体检发现的单个问题 */
export interface FirewallRuleIssue {
  /** 下行数据：级别 warning/info */
  level: FirewallIssueLevel;
  /** 下行数据：问题类型（duplicate_rule/shadowed_rule/wide_open_accept/configured_only） */
  code: string;
  /** 下行数据：问题标题 */
  title: string;
  /** 下行数据：问题说明 */
  detail: string;
  /** 下行数据：建议处理方式 */
  suggestion: string;
  /** 下行数据：相关规则 */
  rules: FirewallRule[];
}

/** 规则体检结果 */
export interface FirewallRuleCheckResult {
  /** 下行数据：是否未发现问题 */
  healthy: boolean;
  /** 下行数据：参与体检的规则条数（不含已跳过的 Docker 规则） */
  total: number;
  /** 下行数据：因属于 Docker 自动配置而跳过体检的规则条数 */
  skipped_docker?: number;
  /** 下行数据：问题列表 */
  issues?: FirewallRuleIssue[] | null;
}

/** 可选防火墙实现 */
export interface FirewallBackendOption {
  /** 下行数据：后端选项值 */
  value: string;
  /** 下行数据：展示名 */
  label: string;
  /** 下行数据：适用操作系统 */
  os: string;
}

/** 端口转发规则（与后端 PortForward 对应；socat 引擎，DB 存档驱动） */
export interface PortForward {
  /** 下行数据：规则ID（uuid） */
  id: string;
  /** 下行数据：协议 tcp/udp */
  protocol: string;
  /** 下行数据：本机入口端口（socat 监听端口） */
  src_port: string;
  /** 下行数据：目标地址（展示时回填 127.0.0.1） */
  dst_ip: string;
  /** 下行数据：目标端口 */
  dst_port: string;
  /** 下行数据：入口网卡 */
  in_iface: string;
  /** 下行数据：备注 */
  remark: string;
  /** 下行数据：是否转发到本机 */
  local: boolean;
  /** 下行数据：运行状态 running/stopped/error */
  status: string;
  /** 下行数据：启停标记 */
  enabled: boolean;
  /** 下行数据：恢复方式 systemd/panel */
  persist_mode: string;
  /** 下行数据：最近一次失败原因（状态为 error 时必有） */
  last_error: string;
  /** 下行数据：实际下发的 socat 命令行（排障用） */
  raw: string;
  /** 下行数据：兜底模式运行中的 pid（0 表示未运行） */
  pid: number;
  /** 下行数据：源端口状态 listening/idle/conflict/unbound（空=尚未完成检测） */
  port_status?: string;
  /** 下行数据：源端口占用者描述（conflict 时给出） */
  port_occupant?: string;
  /** 下行数据：最近一次源端口检测时间（Unix 秒，0=未检测） */
  port_checked_at?: number;
  /** 下行数据：所属节点 UUID（综合视图聚合时前端回填，空表示本机） */
  node_uuid?: string;
  /** 下行数据：所属节点名称（综合视图聚合时前端回填，空表示本机） */
  node_name?: string;
}

/** 端口转发引擎状态（socat） */
export interface ForwardStatus {
  /** 下行数据：转发引擎（固定 socat） */
  engine: string;
  /** 下行数据：socat 是否可用 */
  available: boolean;
  /** 下行数据：是否具备 systemd（决定默认恢复方式） */
  systemd_present: boolean;
  /** 下行数据：当前主恢复方式 systemd/panel */
  persist_mode: string;
  /** 下行数据：是否支持端口转发 */
  supported: boolean;
  /** 下行数据：状态说明 */
  message: string;
}

export type PortForwardListResult = ListResult<PortForward>;
