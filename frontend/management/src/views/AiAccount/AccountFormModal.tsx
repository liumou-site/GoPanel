/** AI 平台账户表单弹窗：选择平台、填写密钥与模型 */
import { useEffect } from "react";
import { AutoComplete, Form, Input, Modal, Select } from "antd";
import type { AiAccount, AiAccountSave, AiPlatform } from "@/types/aiAsset";

interface Props {
  open: boolean;
  editing: AiAccount | null;
  platforms: AiPlatform[];
  saving: boolean;
  onCancel: () => void;
  onSubmit: (data: AiAccountSave) => void;
}

export default function AccountFormModal(props: Props) {
  const { open, editing, platforms, saving, onCancel, onSubmit } = props;
  const [form] = Form.useForm<AiAccountSave>();
  const platformUuid = Form.useWatch("platform_uuid", form);
  const selected = platforms.find((item) => item.uuid === platformUuid);

  useEffect(() => {
    if (!open) return;
    form.setFieldsValue(
      editing
        ? {
            uuid: editing.uuid,
            platform_uuid: editing.platform_uuid,
            name: editing.name,
            api_key: "",
            base_url: editing.base_url,
            quota_url: editing.quota_url,
            model: editing.model,
            enabled: editing.enabled || "on",
            remark: editing.remark,
          }
        : {
            platform_uuid: "",
            name: "",
            api_key: "",
            base_url: "",
            quota_url: "",
            model: "",
            enabled: "on",
            remark: "",
          },
    );
  }, [open, editing, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    onSubmit({ ...values, uuid: editing?.uuid });
  };

  return (
    <Modal
      open={open}
      title={editing ? "编辑 AI 平台账户" : "新增 AI 平台账户"}
      okText="保存"
      cancelText="取消"
      confirmLoading={saving}
      onCancel={onCancel}
      onOk={() => void handleOk()}
      destroyOnHidden
      width={580}
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="platform_uuid"
          label="所属平台"
          rules={[{ required: true, message: "请选择 AI 平台" }]}
        >
          <Select
            placeholder="选择服务商"
            options={platforms.map((item) => ({
              label: item.name,
              value: item.uuid,
            }))}
          />
        </Form.Item>
        <Form.Item
          name="name"
          label="账户名称"
          rules={[{ required: true, message: "请填写账户名称" }]}
        >
          <Input placeholder="如：DeepSeek 生产 Key" />
        </Form.Item>
        <Form.Item
          name="api_key"
          label="API Key"
          rules={[{ required: !editing, message: "请填写 API Key" }]}
          extra={
            editing
              ? `已保存 ${editing.key_mask || "密钥"}，留空表示沿用；修改后需重新验证`
              : "密钥加密保存在面板本地，列表与接口只显示脱敏预览"
          }
        >
          <Input.Password autoComplete="new-password" placeholder="sk-..." />
        </Form.Item>
        <Form.Item
          name="model"
          label="模型"
          extra="留空时使用平台默认模型；可输入清单外的自定义模型名"
        >
          <AutoComplete
            placeholder={selected?.default_model || "如 deepseek-chat"}
            options={(selected?.models || []).map((item) => ({ value: item }))}
          />
        </Form.Item>
        <Form.Item
          name="base_url"
          label="覆盖服务地址（可选）"
          extra="留空使用平台地址；中转/代理可在此单独指定"
        >
          <Input placeholder="https://proxy.example.com/v1" />
        </Form.Item>
        <Form.Item name="quota_url" label="覆盖余额接口（可选）">
          <Input placeholder="https://proxy.example.com/user/balance" />
        </Form.Item>
        <Form.Item name="enabled" label="状态">
          <Select
            options={[
              { label: "启用", value: "on" },
              { label: "停用", value: "off" },
            ]}
          />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input.TextArea rows={2} placeholder="用途、到期时间、额度说明等" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
