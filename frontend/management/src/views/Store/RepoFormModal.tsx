/** 仓库源新增 / 编辑弹窗 */

import { Form, Input, InputNumber, Modal, Switch } from "antd";
import type { FormInstance } from "antd";
import type { StoreRepoFormData } from "@/types/store/request";

interface RepoFormModalProps {
  open: boolean; /** 弹窗是否打开（必填） */
  isEdit: boolean; /** 是否为编辑模式（必填） */
  form: FormInstance<StoreRepoFormData>; /** 父组件传入的表单实例（必填） */
  onOk: () => void; /** 确认提交回调（必填） */
  onCancel: () => void; /** 取消回调（必填） */
}

export default function RepoFormModal({
  open,
  isEdit,
  form,
  onOk,
  onCancel,
}: RepoFormModalProps) {
  return (
    <Modal
      title={isEdit ? "编辑仓库" : "添加仓库"}
      open={open}
      onOk={onOk}
      onCancel={onCancel}
      destroyOnHidden
    >
      <Form form={form} layout="vertical" style={{ marginTop: 12 }}>
        <Form.Item
          name="name"
          label="仓库名称"
          rules={[{ required: true, message: "请填写仓库名称" }]}
        >
          <Input placeholder="例如：GoPanel 中心商店" />
        </Form.Item>
        <Form.Item
          name="url"
          label="仓库地址"
          rules={[{ required: true, message: "请填写仓库地址" }]}
          extra="支持 http(s) 索引地址或本地目录，例如 https://cnb.cool/xxx/store"
        >
          <Input placeholder="https://example.com/store" />
        </Form.Item>
        <Form.Item
          name="branch"
          label="分支"
          extra="仅代码托管平台的目录地址需要，静态直链可忽略"
        >
          <Input placeholder="main" />
        </Form.Item>
        <Form.Item name="description" label="描述">
          <Input placeholder="可选" />
        </Form.Item>
        <Form.Item name="priority" label="优先级">
          <InputNumber style={{ width: "100%" }} min={0} max={9999} />
        </Form.Item>
        <Form.Item name="enabled" label="启用" valuePropName="checked">
          <Switch
            checkedChildren="启用"
            unCheckedChildren="停用"
            onChange={(checked) =>
              form.setFieldValue("enabled", checked ? "1" : "0")
            }
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
