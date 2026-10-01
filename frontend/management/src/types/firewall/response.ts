/** 防火墙运行状态 */
import type { ListResult } from "../common";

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

/** 执行环境（是否容器内、是否已挂载宿主机） */
export interface FirewallEnvironment {
  /** 下行数据：宿主机根挂载点（空=直接管理本机） */
  host_root: string;
  /** 下行数据：是否在容器内 */
  in_container: boolean;
  /** 下行数据：是否已直接处于宿主机内核命名空间（共享 pid+net） */
  host_kernel: boolean;
  /** 下行数据：命令是否作用于宿主机（宿主机直连或已挂载宿主机） */
  manage_host: boolean;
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
}

export type FirewallRuleListResult = ListResult<FirewallRule>;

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
  /** 下行数据：参与体检的规则条数 */
  total: number;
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

/** 端口转发规则（与后端 PortForward 对应） */
export interface PortForward {
  /** 下行数据：规则ID */
  id: string;
  /** 下行数据：转发后端 */
  backend: string;
  /** 下行数据：协议 */
  protocol: string;
  /** 下行数据：本机入口端口 */
  src_port: string;
  /** 下行数据：目标地址 */
  dst_ip: string;
  /** 下行数据：目标端口 */
  dst_port: string;
  /** 下行数据：入口网卡 */
  in_iface: string;
  /** 下行数据：备注 */
  remark: string;
  /** 下行数据：是否转发到本机 */
  local: boolean;
  /** 下行数据：生效状态 active/missing */
  status: string;
  /** 下行数据：原始规则文本 */
  raw: string;
}

/** 端口转发后端状态 */
export interface ForwardStatus {
  /** 下行数据：转发后端 */
  backend: string;
  /** 下行数据：是否可用 */
  available: boolean;
  /** 下行数据：结构是否已初始化绑定 */
  enabled: boolean;
  /** 下行数据：内核转发是否开启 */
  ip_forward: boolean;
  /** 下行数据：是否支持 */
  supported: boolean;
  /** 下行数据：状态说明 */
  message: string;
}

/** 端口转发后端选项 */
export interface ForwardBackendOption {
  /** 下行数据：后端值 */
  value: string;
  /** 下行数据：展示名 */
  label: string;
  /** 下行数据：是否已安装 */
  present: boolean;
}

export type PortForwardListResult = ListResult<PortForward>;
