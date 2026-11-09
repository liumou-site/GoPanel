/** AI 助手配置视图：已保存的服务配置列表 + 添加/编辑弹窗 */
import { useState } from "react";
import {
  Alert,
  Button,
  Empty,
  Form,
  List,
  Popconfirm,
  Space,
  Tag,
  Typography,
} from "antd";
import {
  CheckCircleOutlined,
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
} from "@ant-design/icons";
import type { AiConfigView } from "@/types/ai";
import ConfigFormModal, { type AiConfigFormValues } from "./ConfigFormModal";
import type { AiConfigState } from "./useAiConfig";

const { Text } = Typography;

interface Props {
  config: AiConfigState;
}

export default function ConfigPanel({ config }: Props) {
  const [form] = Form.useForm<AiConfigFormValues>();
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<AiConfigView | null>(null);
  const [saving, setSaving] = useState(false);

  const openAdd = () => {
    setEditing(null);
    form.setFieldsValue({
      provider: "deepseek",
      name: "",
      api_key: "",
      base_url: "",
      model: "",
    });
    setOpen(true);
  };

  const openEdit = (item: AiConfigView) => {
    setEditing(item);
    form.setFieldsValue({
      provider: item.provider,
      name: item.name,
      api_key: "",
      base_url: item.base_url,
      model: item.model,
    });
    setOpen(true);
  };

  const submit = async () => {
    setSaving(true);
    const values = form.getFieldsValue();
    const ok = await config.save({
      id: editing?.id,
      name: values.name,
      provider: values.provider,
      base_url: values.base_url,
      model: values.model,
      api_key: values.api_key,
    });
    setSaving(false);
    if (ok) setOpen(false);
  };

  const providerName = (item: AiConfigView) =>
    config.providers.find((one) => one.id === item.provider)?.name ||
    item.provider;

  return (
    <div className="ai-config-panel">
      <Alert
        type="info"
        showIcon
        className="ai-config-intro"
        message="使用你自己的 API Key"
        description="DeepSeek / 小米 MiMo 官方模型清单由各官方接口实时获取；选择自定义服务地址时可手填模型名。建议先测试连接再保存。"
      />
      <Button
        type="primary"
        block
        icon={<PlusOutlined />}
        className="ai-config-add"
        onClick={openAdd}
      >
        添加服务配置
      </Button>
      <List
        className="ai-config-list"
        loading={config.loading}
        dataSource={config.list}
        locale={{ emptyText: <Empty description="尚未添加 AI 服务配置" /> }}
        renderItem={(item) => (
          <List.Item
            className={`ai-config-item ${item.id === config.activeId ? "is-active" : ""}`}
            actions={[
              <Button
                key="activate"
                type="text"
                size="small"
                icon={<CheckCircleOutlined />}
                disabled={item.id === config.activeId}
                onClick={() => void config.activate(item.id)}
              >
                {item.id === config.activeId ? "使用中" : "启用"}
              </Button>,
              <Button
                key="edit"
                type="text"
                size="small"
                icon={<EditOutlined />}
                onClick={() => openEdit(item)}
              >
                编辑
              </Button>,
              <Popconfirm
                key="delete"
                title="删除该配置？"
                description="删除后使用该服务的对话将不可继续"
                okText="删除"
                cancelText="取消"
                onConfirm={() => void config.remove(item.id)}
              >
                <Button
                  type="text"
                  size="small"
                  danger
                  icon={<DeleteOutlined />}
                >
                  删除
                </Button>
              </Popconfirm>,
            ]}
          >
            <List.Item.Meta
              title={
                <Space size={6}>
                  <span>{item.name}</span>
                  {item.id === config.activeId && (
                    <Tag color="blue">当前使用</Tag>
                  )}
                </Space>
              }
              description={
                <div className="ai-config-meta">
                  <span>{providerName(item)}</span>
                  <span className="ai-config-model">{item.model}</span>
                  <Text type="secondary">{item.key_mask || "未设置密钥"}</Text>
                </div>
              }
            />
          </List.Item>
        )}
      />
      <ConfigFormModal
        form={form}
        open={open}
        editing={editing}
        providers={config.providers}
        saving={saving}
        fetchModels={config.fetchModels}
        test={config.test}
        onSubmit={() => void submit()}
        onCancel={() => setOpen(false)}
      />
    </div>
  );
}
