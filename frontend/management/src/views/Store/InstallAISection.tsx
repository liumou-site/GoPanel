/**
 * 安装向导 AI 平台账户绑定区块（app.toml 声明 [ai] 时渲染）。
 * 仅列出已验证账户；密钥由后端解密后注入应用 .env，前端不接触任何凭据。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Form,
  Input,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import type { FormInstance } from "antd";
import { getAiAccounts } from "@/api/aiAssets";
import type { AiAccount } from "@/types/aiAsset";
import type { StoreAppAI } from "@/types/store/options";
import { reportError } from "@/utils/error";

/** 安装表单动态字段键（提交时随 values 上传，后端拆出后不写入 .env） */
export const AI_FIELD_ACCOUNT = "ai_0_account_uuid";
export const AI_FIELD_MODEL = "ai_0_model";

interface Props {
  ai: StoreAppAI;
  form: FormInstance;
}

export default function InstallAISection({ ai, form }: Props) {
  const [accounts, setAccounts] = useState<AiAccount[]>([]);
  const [loading, setLoading] = useState(false);
  const selected = Form.useWatch(AI_FIELD_ACCOUNT, form);
  const account = accounts.find((item) => item.uuid === selected);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setAccounts(await getAiAccounts({ verified_only: true }));
    } catch (err) {
      message.error(reportError(err, "加载已验证 AI 平台账户失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (account && !form.getFieldValue(AI_FIELD_MODEL)) {
      form.setFieldValue(AI_FIELD_MODEL, account.model);
    }
  }, [account, form]);

  const options = accounts.map((item) => ({
    label: `${item.name} · ${item.platform_name} · ${item.model || "默认模型"}`,
    value: item.uuid,
  }));
  const envKeys = [
    ai.env?.api_key || "平台专用变量名 / OPENAI_API_KEY",
    ai.env?.base_url || "OPENAI_BASE_URL",
    ai.env?.model || "AI_MODEL",
  ];

  return (
    <div className="install-ai-section">
      <Typography.Title level={5} style={{ marginBottom: 8 }}>
        AI 平台账户
        {ai.required ? (
          <Tag color="blue" style={{ marginLeft: 8 }}>
            必选
          </Tag>
        ) : (
          <Tag style={{ marginLeft: 8 }}>可选</Tag>
        )}
      </Typography.Title>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="选择已验证账户后自动完成配置"
        description={`安装时会把 API Key、服务地址与模型写入应用环境（变量名：${envKeys.join(" / ")}），密钥不会出现在计划预览或日志中。`}
      />
      <Form.Item
        name={AI_FIELD_ACCOUNT}
        label="绑定账户"
        rules={
          ai.required
            ? [{ required: true, message: "请选择一个已验证的 AI 平台账户" }]
            : []
        }
        extra={
          accounts.length
            ? undefined
            : "暂无已验证账户，请先在「AI 平台 → 平台账户」中完成连接验证"
        }
      >
        <Select
          showSearch
          optionFilterProp="label"
          allowClear={!ai.required}
          loading={loading}
          placeholder="选择 AI 平台账户"
          options={options}
        />
      </Form.Item>
      {account ? (
        <Space size={6} style={{ marginBottom: 12 }}>
          <Tag color="green">已验证</Tag>
          <Tag>{account.platform_name}</Tag>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {account.key_mask || "密钥已加密保存"}
          </Typography.Text>
        </Space>
      ) : null}
      <Form.Item
        name={AI_FIELD_MODEL}
        label="模型（可选）"
        extra="留空使用账户中配置的默认模型"
      >
        <Input placeholder={account?.model || "如 deepseek-chat"} />
      </Form.Item>
    </div>
  );
}
