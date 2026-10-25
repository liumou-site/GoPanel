/**
 * 系统设置 — HTTPS 证书
 *
 * 面板端口直出 HTTPS（配置 tls_enable）时的证书源管理：
 * 自建 CA 签发（默认）↔ 自定义证书。自定义证书两种来源：
 *   - 从证书资产列表选择（证书管理里的 ACME / 手工导入证书，导出即绑定，
 *     资产续期后自动同步到面板 HTTPS）；
 *   - 手动粘贴 PEM（一次性，不绑定资产）。
 * 切换热生效、无需重启；开关本身在配置文件，未启用时给出开启指引。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Radio,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { SaveOutlined } from "@ant-design/icons";
import {
  getTlsState,
  saveTlsSource,
  type TlsCertInfo,
  type TlsState,
} from "@/api/tls_settings";
import { formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";

/** 证书摘要卡片（SAN / 签发者 / 有效期） */
function CertInfoCard({ info }: { info: TlsCertInfo | null }) {
  if (!info) return <Typography.Text type="secondary">未配置</Typography.Text>;
  return (
    <Space direction="vertical" size={2}>
      <Space size={6} wrap>
        <Typography.Text>主题 {info.subject}</Typography.Text>
        <Tag>签发者 {info.issuer}</Tag>
      </Space>
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        有效期 {formatDateTime(info.not_before * 1000)} ~{" "}
        {formatDateTime(info.not_after * 1000)}
      </Typography.Text>
      <Typography.Text
        type="secondary"
        style={{ fontSize: 12 }}
        ellipsis={{ tooltip: info.sans.join("、") }}
      >
        覆盖 {info.sans.join("、")}
      </Typography.Text>
    </Space>
  );
}

export default function TlsTab() {
  const [form] = Form.useForm();
  const [state, setState] = useState<TlsState | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getTlsState();
      setState(data);
      form.setFieldsValue({
        source: data.source,
        customMode: data.bound_asset ? "asset" : "paste",
        assetUuid: data.bound_asset || undefined,
      });
    } catch (err) {
      message.error(reportError(err, "读取 HTTPS 配置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      const viaAsset =
        values.source === "custom" && values.customMode === "asset";
      const saved = await saveTlsSource({
        source: values.source,
        asset_uuid: viaAsset ? values.assetUuid : undefined,
        cert: values.source === "custom" && !viaAsset ? values.cert : undefined,
        key: values.source === "custom" && !viaAsset ? values.key : undefined,
      });
      setState(saved);
      message.success("证书源已切换（热生效，无需重启）");
    } catch (err) {
      message.error(reportError(err, "切换失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  const source = Form.useWatch("source", form) ?? state?.source ?? "self";
  const customMode = Form.useWatch("customMode", form) ?? "asset";

  return (
    <Card loading={loading} title="HTTPS 证书">
      <Alert
        type={state?.enabled ? "info" : "warning"}
        showIcon
        style={{ marginBottom: 16 }}
        message={
          state?.enabled
            ? "面板端口以 HTTPS 运行，切换证书源热生效（无需重启）"
            : "面板当前以 HTTP 运行"
        }
        description={
          <span>
            {state?.hint}{" "}
            <Typography.Link
              href="https://docs.gopanel.liumou.site/deploy/ca-trust"
              target="_blank"
              rel="noreferrer"
            >
              如何将自建 CA 导入系统 / 浏览器受信任区域 →
            </Typography.Link>
          </span>
        }
      />
      {state ? (
        <Space direction="vertical" size={12} style={{ width: "100%" }}>
          <div>
            <Typography.Text strong>自建证书（自有 CA 签发）</Typography.Text>
            <div style={{ marginTop: 4 }}>
              <CertInfoCard info={state.self} />
            </div>
          </div>
          <div>
            <Typography.Text strong>
              自定义证书
              {state.bound_asset ? "（绑定证书资产，续期自动同步）" : ""}
            </Typography.Text>
            <div style={{ marginTop: 4 }}>
              <CertInfoCard info={state.custom} />
            </div>
          </div>
          <Form form={form} layout="vertical">
            <Form.Item name="source" label="当前使用的证书源">
              <Radio.Group>
                <Radio.Button value="self">自建证书</Radio.Button>
                <Radio.Button value="custom">自定义证书</Radio.Button>
              </Radio.Group>
            </Form.Item>
            {source === "custom" ? (
              <>
                <Form.Item name="customMode" label="证书来源">
                  <Radio.Group>
                    <Radio.Button value="asset">从证书资产选择</Radio.Button>
                    <Radio.Button value="paste">手动粘贴 PEM</Radio.Button>
                  </Radio.Group>
                </Form.Item>
                {customMode === "asset" ? (
                  <Form.Item
                    name="assetUuid"
                    label="证书资产（证书管理中的证书；选择即导出并绑定，续期后自动同步到面板）"
                    rules={[{ required: true, message: "选择一个证书资产" }]}
                  >
                    <Select
                      placeholder="选择证书资产"
                      showSearch
                      optionFilterProp="label"
                      options={(state.assets || []).map((a) => ({
                        value: a.uuid,
                        label: `${a.name}（${a.domains.join("、") || "无域名"} · ${formatDateTime(a.not_after * 1000)} 到期）`,
                      }))}
                    />
                  </Form.Item>
                ) : (
                  <>
                    <Form.Item
                      name="cert"
                      label="证书 PEM"
                      rules={[{ required: true, message: "粘贴证书 PEM" }]}
                    >
                      <Input.TextArea
                        rows={4}
                        placeholder={"-----BEGIN CERTIFICATE-----\n…"}
                      />
                    </Form.Item>
                    <Form.Item
                      name="key"
                      label="私钥 PEM"
                      rules={[{ required: true, message: "粘贴私钥 PEM" }]}
                    >
                      <Input.TextArea
                        rows={4}
                        placeholder={"-----BEGIN PRIVATE KEY-----\n…"}
                      />
                    </Form.Item>
                  </>
                )}
              </>
            ) : null}
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={save}
            >
              保存切换
            </Button>
          </Form>
        </Space>
      ) : null}
    </Card>
  );
}
