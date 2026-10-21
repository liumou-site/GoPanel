export interface FirewallRuleForm {
  /** 上行参数：防火墙后端实现（firewalld/iptables 等），可选 */
  backend?: string;
  /** 上行参数：动作 accept/drop/reject */
  action: string;
  /** 上行参数：方向 in/out */
  direction: string;
  /** 上行参数：协议 tcp/udp/icmp，可选 */
  protocol?: string;
  /** 上行参数：端口/端口段，可选 */
  port?: string;
  /** 上行参数：来源地址，可选 */
  source?: string;
  /** 上行参数：目标地址，可选 */
  dest?: string;
  /** 上行参数：区域（firewalld zone），可选 */
  zone?: string;
  /** 上行参数：是否持久化（缺省 true；传 false = 仅本次运行，重启后失效） */
  permanent?: boolean;
  /** 上行参数：备注，可选 */
  remark?: string;
}

/** 端口转发新增表单（与后端 PortForwardOption 对应；socat 引擎无后端选择） */
export interface PortForwardForm {
  /** 上行参数：协议 tcp/udp */
  protocol: string;
  /** 上行参数：本机入口端口（socat 监听） */
  src_port: string;
  /** 上行参数：目标地址，127.0.0.1 或空表示本机 */
  dst_ip?: string;
  /** 上行参数：目标端口 */
  dst_port: string;
  /** 上行参数：入口网卡，可选 */
  in_iface?: string;
  /** 上行参数：备注，可选 */
  remark?: string;
}

/** 防火墙规则列表 / 规则体检的查询条件（留空的字段不参与筛选） */
export interface FirewallRuleQuery {
  /** 上行参数：防火墙后端实现（firewalld/iptables 等），可选 */
  backend?: string;
  /** 上行参数：方向 in/out，可选 */
  direction?: string;
  /** 上行参数：动作 allow/deny/reject，可选 */
  action?: string;
  /** 上行参数：协议 tcp/udp，可选 */
  protocol?: string;
  /** 上行参数：端口（单端口 / 列表 / 范围均可命中），可选 */
  port?: string;
  /** 上行参数：来源地址（IP 或 CIDR 片段），可选 */
  source?: string;
  /** 上行参数：关键字（端口 / IP / 表链 / 备注 / 原始文本），可选 */
  keyword?: string;
  /** 上行参数：页码（缺省 1） */
  page?: number;
  /** 上行参数：每页条数（缺省 20；-1 表示不分页，综合视图聚合用） */
  size?: number;
  /** 上行参数：是否在分页前剔除 Docker 自动规则（缺省 false） */
  exclude_docker?: boolean;
}

/** 端口转发列表查询条件（分页） */
export interface PortForwardQuery {
  /** 上行参数：页码（缺省 1） */
  page?: number;
  /** 上行参数：每页条数（缺省 20；-1 表示不分页，综合视图聚合用） */
  size?: number;
}
