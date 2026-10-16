/**
 * 主机节点编辑表单（仅编辑：节点只能由节点自助注册产生，
 * 主节点不再提供「新增节点」入口）。
 */
export interface HostNodeFormData {
  /** 上行参数：节点备注名 */
  name: string;
  /** 上行参数：节点地址（IP 或域名，可省略协议，后端按 http 补全） */
  address: string;
  /** 下行参数：备注，可选 */
  remark?: string;
}

/**
 * 本机接入信息（子节点侧）。
 * 主节点地址 + 令牌都由主节点给出：地址取它当前访问的 URL，令牌由它签发。
 */
export interface NodeAgentJoinData {
  /** 上行参数：主节点访问地址，如 http://10.0.0.1:12395 */
  master: string;
  /** 上行参数：节点接入令牌 */
  token: string;
}
