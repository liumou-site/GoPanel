/** AI 平台表单弹窗：接口地址、鉴权、注入变量与模型清单 */
import { useEffect } from "react";
import { Form, Input, InputNumber, Modal, Select } from "antd";
import type { AiPlatform, AiPlatformSave } from "@/types/aiAsset";

interface Props {
  open: boolean;
  editing: AiPlatform | null;
  saving: boolean;
  onCancel: () => void;
  onSubmit: (data: AiPlatformSave) => void;
}

export default function PlatformFormModal(props: Props) {
  const { open, editing, saving, onCancel, onSubmit } = props;
  const [form] = Form.useForm<AiPlatformSave>();

  useEffect(() => {
    if (!open) return;
    form.setFieldsValue(
      editing
        ? { ...editing, models: editing.models || [] }
        : {
            key: "",
            name: "",
            base_url: "",
            models_url: "",
            quota_url: "",
            quota_auth_type: "bearer",
            env_key: "",
            api_type: "openai_completions",
            auth_mode: "bearer",
            default_model: "",
            models: [],
            sort: 100,
          },
    );
  }, [open, editing, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    onSubmit({
      ...values,
      uuid: editing?.uuid,
      models: values.models || [],
      sort: values.sort ?? 100,
    });
  };

  return (
    <Modal
      open={open}
      title={editing ? "编辑 AI 平台" : "新增 AI 平台"}
      okText="保存"
      cancelText="取消"
      confirmLoading={saving}
      onCancel={onCancel}
      onOk={() => void handleOk()}
      destroyOnHidden
      width={620}
    >
      <Form form={form} layout="vertical" className="ai-config-form">
        <Form.Item
          name="key"
          label="平台标识"
          rules={[{ required: true, message: "请填写唯一标识，如 deepseek" }]}
          extra={
            editing?.builtin
              ? "内置平台标识不可修改"
              : "用于区分服务商，保存后不建议修改"
          }
        >
          <Input disabled={!!editing?.builtin} placeholder="my-provider" />
        </Form.Item>
        <Form.Item
          name="name"
          label="平台名称"
          rules={[{ required: true, message: "请填写平台名称" }]}
        >
          <Input placeholder="如：DeepSeek 官方" />
        </Form.Item>
        <Form.Item
          name="base_url"
          label="对话服务地址"
          extra="OpenAI 兼容地址，如 https://api.deepseek.com"
        >
          <Input placeholder="https://..." />
        </Form.Item>
        <Form.Item
          name="models_url"
          label="模型清单接口"
          extra="留空时按服务地址自动拼接 /models"
        >
          <Input placeholder="https://api.example.com/v1/models" />
        </Form.Item>
        <Form.Item
          name="quota_url"
          label="余额查询接口"
          extra="留空时回退到 OpenAI 风格 /v1/dashboard/billing/credit_summary"
        >
          <Input placeholder="https://api.example.com/user/balance" />
        </Form.Item>
        <Form.Item name="quota_auth_type" label="余额接口鉴权">
          <Select
            options={[
              { label: "Bearer Token（默认）", value: "bearer" },
              { label: "Raw Key（智谱等，直接传密钥）", value: "raw" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="env_key"
          label="应用注入变量名"
          extra="安装 AI 应用时写入 .env 的 API Key 变量名"
        >
          <Input placeholder="MY_PROVIDER_API_KEY" />
        </Form.Item>
        <Form.Item name="default_model" label="默认模型">
          <Input placeholder="如 deepseek-chat" />
        </Form.Item>
        <Form.Item
          name="models"
          label="可选模型清单"
          extra="输入后回车添加；也可在列表页用账户密钥同步官方清单"
        >
          <Select
            mode="tags"
            tokenSeparators={[","]}
            placeholder="deepseek-chat, deepseek-reasoner"
          />
        </Form.Item>
        <Form.Item name="sort" label="排序（越小越靠前）">
          <InputNumber min={0} max={9999} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input.TextArea rows={2} placeholder="用途、额度说明等" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
