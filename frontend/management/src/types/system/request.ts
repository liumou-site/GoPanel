/** 端口筛选参数 */
export interface PortQuery {
  /** 协议筛选：tcp / tcp6 / udp / udp6 / all（不传表示不筛选，tcp 与 udp 同时包含对应 IPv6 项） */
  protocol?: string;
  /** 关键字：匹配端口号、协议、监听地址、进程号、进程名、进程路径与命令行 */
  keyword?: string;
}
