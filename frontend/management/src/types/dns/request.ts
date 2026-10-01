export interface DNSRecordFormData {
  /** 上行参数：所属域名ID */
  domain_id: number;
  /** 上行参数：主机记录名（如 www） */
  host: string;
  /** 上行参数：记录类型（A/CNAME/TXT 等） */
  type: string;
  /** 上行参数：记录值 */
  value: string;
  /** 上行参数：TTL（秒），可选 */
  ttl?: number;
  /** 上行参数：启用状态，可选 */
  status?: string;
  /** 上行参数：备注，可选 */
  remark?: string;
}
