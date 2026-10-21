/**
 * 主机节点编辑表单（仅编辑：节点只能由「子节点申请 → 主节点审批」产生，
 * 主节点不提供「新增节点」入口）。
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
 * 本机接入申请（子节点侧）。
 * 只填主节点地址：保存后本机自动提交申请，等主节点管理员同意并下发
 * 与该节点 UUID 绑定的专属 API Key。
 */
export interface NodeAgentJoinData {
  /** 上行参数：主节点访问地址，如 http://10.0.0.1:12395 */
  master: string;
  /** 上行参数：主节点访问本机面板的地址（可选，缺省自动推断） */
  address?: string;
}

/** 拒绝接入申请（主节点侧） */
export interface HostNodeRejectData {
  /** 上行参数：拒绝原因（会回传给申请方展示） */
  remark?: string;
}
