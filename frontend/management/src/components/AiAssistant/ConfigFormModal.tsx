/**
 * AI 服务「添加/编辑」弹窗：服务商三选一、API Key、服务地址与模型。
 *
 * - DeepSeek / 小米官方：地址固定只读，模型只能从官方 /models 下拉选择，无任何手填入口；
 * - 自定义地址：地址与模型名均由用户手填；
 * - 内置「测试连接」按钮，未通过时保存会二次确认。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Form, Input, Modal, Select, Typography } from "antd";
import type { FormInstance } from "antd";
import { ThunderboltOutlined } from "@ant-design/icons";
import type {
  AiConfigView,
  AiDraft,
  AiModelsView,
  AiProvider,
  AiProviderInfo,
  AiTestResult,
} from "@/types/ai";
import TestResultBar from "./TestResultBar";
import ModelField from "./ModelField";

const { Text } = Typography;

export interface AiConfigFormValues {
  name?: string;
  provider: AiProvider;
  base_url?: string;
  model: string;
  api_key?: string;
}

interface Props {
  /** 表单实例由父级创建并传入（项目表单弹窗规范） */
  form: FormInstance<AiConfigFormValues>;
  open: boolean;
  editing: AiConfigView | null;
  providers: AiProviderInfo[];
  saving: boolean;
  fetchModels: (draft: AiDraft) => Promise<AiModelsView>;
  test: (draft: AiDraft) => Promise<AiTestResult>;
  onSubmit: () => void;
  onCancel: () => void;
}

export default function ConfigFormModal(props: Props) {
  const {
    form,
    open,
    editing,
    providers,
    saving,
    fetchModels,
    test,
    onSubmit,
    onCancel,
  } = props;
  const provider = Form.useWatch("provider", form);
  const info = providers.find((item) => item.id === provider);
  const official = info?.model_mode === "select";
  const [models, setModels] = useState<string[]>([]);
  const [modelError, setModelError] = useState("");
  const [modelsLoading, setModelsLoading] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<AiTestResult | null>(null);

  const draft = useCallback((): AiDraft => {
    const values = form.getFieldsValue();
    return {
      config_id: editing?.id,
      provider: values.provider,
      base_url: official ? undefined : values.base_url,
      model: values.model,
      api_key: values.api_key,
    };
  }, [form, editing, official]);

  const loadModels = useCallback(async () => {
    if (!official) {
      setModels([]);
      setModelError("");
      return;
    }
    setModelsLoading(true);
    const result = await fetchModels(draft());
    setModels(result.models || []);
    setModelError(result.error || "");
    setModelsLoading(false);
  }, [official, fetchModels, draft]);

  useEffect(() => {
    if (!open) return;
    setTestResult(null);
    setModels([]);
    setModelError("");
    if (official) void loadModels();
  }, [open, official, loadModels, provider]);

  const validate = () => form.validateFields().catch(() => null);

  const runTest = async () => {
    if (!(await validate())) return;
    setTesting(true);
    try {
      setTestResult(await test(draft()));
    } finally {
      setTesting(false);
    }
  };

  const handleOk = async () => {
    if (!(await validate())) return;
    if (testResult && !testResult.ok) {
      Modal.confirm({
        title: "测试连接未通过",
        content:
          "当前配置的连接测试未通过，保存后 AI 助手可能无法正常工作。仍要保存吗？",
        okText: "仍要保存",
        cancelText: "返回修改",
        onOk: () => onSubmit(),
      });
      return;
    }
    onSubmit();
  };

  return (
    <Modal
      open={open}
      title={editing ? "编辑 AI 服务配置" : "添加 AI 服务配置"}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={saving}
      okText="保存"
      cancelText="取消"
      destroyOnHidden
      width={520}
    >
      <Form form={form} layout="vertical" className="ai-config-form">
        <Form.Item
          name="provider"
          label="服务商"
          rules={[{ required: true, message: "请选择服务商" }]}
        >
          <Select
            options={providers.map((item) => ({
              label: item.name,
              value: item.id,
            }))}
            onChange={() => {
              form.setFieldValue("model", undefined);
              form.setFieldValue("base_url", undefined);
              setTestResult(null);
            }}
          />
        </Form.Item>
        <Form.Item name="name" label="名称（可选）">
          <Input placeholder="如：DeepSeek 生产环境" />
        </Form.Item>
        <Form.Item
          name="api_key"
          label="API Key"
          rules={[{ required: !editing, message: "请填写 API Key" }]}
          extra="密钥加密保存在面板本地，编辑时留空表示沿用已保存的密钥"
        >
          <Input.Password
            autoComplete="new-password"
            placeholder={
              editing?.key_mask
                ? `已保存 ${editing.key_mask}，留空沿用`
                : "sk-..."
            }
          />
        </Form.Item>
        <Form.Item
          name="base_url"
          label="服务地址"
          rules={[{ required: !official, message: "请填写自定义服务地址" }]}
          extra={
            official
              ? "官方服务商地址由系统固定，不可修改"
              : "填写 OpenAI 兼容服务地址，如 https://proxy.example.com/v1"
          }
        >
          <Input
            placeholder={info?.base_url || "https://..."}
            readOnly={official}
          />
        </Form.Item>
        <ModelField
          official={official}
          models={models}
          modelsLoading={modelsLoading}
          modelError={modelError}
          onRefresh={() => void loadModels()}
        />
        <div className="ai-test-row">
          <Button
            icon={<ThunderboltOutlined />}
            loading={testing}
            onClick={() => void runTest()}
          >
            测试连接
          </Button>
          <Text type="secondary">验证地址、密钥与所选模型是否可用</Text>
        </div>
        <TestResultBar result={testResult} />
        <Alert
          type="info"
          showIcon
          message="AI 不会自动执行命令，每条建议都需你逐条审批后才会运行。"
        />
      </Form>
    </Modal>
  );
}
