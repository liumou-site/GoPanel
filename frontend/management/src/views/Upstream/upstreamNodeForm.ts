/** 后端节点新增/编辑表单类型与默认值 */

export interface NodeFormValue {
  name: string;
  address: string;
  port: number;
  status: string;
  remark?: string;
}

export const emptyNodeForm: NodeFormValue = {
  name: "",
  address: "",
  port: 80,
  status: "enabled",
  remark: "",
};
