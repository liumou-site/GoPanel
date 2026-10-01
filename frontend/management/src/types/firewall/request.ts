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
  /** 上行参数：备注，可选 */
  remark?: string;
}

/** 端口转发新增表单（与后端 PortForwardOption 对应） */
export interface PortForwardForm {
  /** 上行参数：转发后端 iptables/nftables，可选（空=自动） */
  backend?: string;
  /** 上行参数：协议 tcp/udp */
  protocol: string;
  /** 上行参数：本机入口端口 */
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
