export interface HostNodeFormData {
  /** 上行参数：节点备注名 */
  name: string;
  /** 上行参数：节点地址（IP 或域名） */
  address: string;
  /** 上行参数：节点接入令牌 */
  token: string;
  /** 上行参数：启用状态，可选 */
  status?: string;
  /** 上行参数：备注，可选 */
  remark?: string;
}
