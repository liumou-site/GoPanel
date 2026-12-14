/** 后端节点新增/编辑弹窗 */

import { Form, Input, InputNumber, Modal, Select } from "antd";
import type { FormInstance } from "antd";
import type { UpstreamNodeItem } from "@/types/manager/network/response";
import type { NodeFormValue } from "./upstreamNodeForm";

interface UpstreamNodeFormModalProps {
  open: boolean; /** 是否显示 */
  editing: UpstreamNodeItem | null; /** 编辑对象（空=新增） */
  form: FormInstance<NodeFormValue>; /** 页面维护的表单实例 */
  onSubmit: () => void; /** 提交回调 */
  onCancel: () => void; /** 取消回调 */
  confirmLoading?: boolean; /** 提交中（可选） */
}

export default function UpstreamNodeFormModal({
  open,
  editing,
  form,
  onSubmit,
  onCancel,
  confirmLoading,
}: UpstreamNodeFormModalProps) {
  return (
    <Modal
      title={editing?.uuid ? "编辑后端节点" : "新增后端节点"}
      open={open}
      onOk={onSubmit}
      onCancel={onCancel}
      confirmLoading={confirmLoading}
      destroyOnHidden
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        <Form.Item
          label="节点名称"
          name="name"
          rules={[{ required: true, message: "请输入节点名称" }]}
        >
          <Input placeholder="如：app-web-8080" />
        </Form.Item>
        <Form.Item
          label="节点协议"
          name="protocol"
          tooltip="协议属于后端节点：HTTP/HTTPS 决定健康探测方式；上游组只组合节点"
        >
          <Select
            options={[
              { value: "http", label: "HTTP" },
              { value: "https", label: "HTTPS" },
              { value: "tcp", label: "TCP" },
              { value: "grpc", label: "GRPC" },
            ]}
          />
        </Form.Item>
        <Form.Item
          label="地址"
          name="address"
          rules={[{ required: true, message: "请输入节点地址" }]}
        >
          <Input placeholder="IP 或域名，如 127.0.0.1" />
        </Form.Item>
        <Form.Item
          label="端口"
          name="port"
          rules={[{ required: true, message: "请输入端口" }]}
        >
          <InputNumber min={1} max={65535} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item label="状态" name="status">
          <Select
            options={[
              { value: "enabled", label: "启用" },
              { value: "disabled", label: "禁用" },
            ]}
          />
        </Form.Item>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
