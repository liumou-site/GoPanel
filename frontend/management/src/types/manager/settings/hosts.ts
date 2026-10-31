/** 系统设置 — 主机 hosts（/etc/hosts）管理类型 */

/** /etc/hosts 的一行：entry = 解析记录，raw = 原样保留行（注释 / 空行 / 历史遗留） */
export interface HostLine {
  kind: "entry" | "raw";
  /** entry：是否启用（禁用 = 行首注释） */
  enabled?: boolean;
  /** entry：IP（IPv4 / IPv6） */
  ip?: string;
  /** entry：主机名列表 */
  hostnames?: string[];
  /** entry：行尾 # 后的备注 */
  comment?: string;
  /** raw：原文 */
  raw?: string;
}

/** /etc/hosts 现状视图 */
export interface HostsView {
  path: string;
  writable: boolean;
  lines: HostLine[];
  warnings?: string[];
}

/** 保存请求体（整表回传，与查询同构） */
export interface HostsSaveParams {
  lines: HostLine[];
}
