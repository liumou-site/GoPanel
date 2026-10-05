/** DNS 账号新增/编辑表单 Modal（按厂商动态渲染字段，支持保存前测试连接） */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  message,
  Modal,
  Select,
  Typography,
} from "antd";
import { ApiOutlined, ExportOutlined } from "@ant-design/icons";
import { testDNSAccount } from "@/api/dns_account";
import type {
  CertProviderItem,
  DNSProviderItem,
} from "@/types/dns/account/response";
import type { DNSAccountFormData } from "@/types/dns/account/request";
import { reportError } from "@/utils/error";
import "./dns.css";

interface DNSAccountFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  isEdit: boolean; /** 是否为编辑模式（必填） */
  providers: DNSProviderItem[]; /** 可选 DNS 厂商列表（必填） */
  certProviders?: CertProviderItem[]; /** 可选证书平台列表（可选） */
  record?:
    | (DNSAccountFormData & {
        id?: number;
        uuid?: string;
        access_key_mask?: string;
      })
    | null; /** 编辑时的账号记录（可选；access_key_mask 用于占位提示） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (data: DNSAccountFormData) => Promise<void>; /** 提交回调（必填） */
}

export default function DNSAccountForm({
  open,
  isEdit,
  providers,
  certProviders = [],
  record,
  onCancel,
  onSubmit,
}: DNSAccountFormProps) {
  const [form] = Form.useForm<DNSAccountFormData>();
  const [provider, setProvider] = useState<string>(record?.provider || "");
  const [certProvider, setCertProvider] = useState<string>(
    record?.cert_provider || "acme",
  );
  const [submitting, setSubmitting] = useState(false);
  const [testing, setTesting] = useState(false);

  useEffect(() => {
    if (open) {
      const initial = record?.provider || providers[0]?.value || "";
      setProvider(initial);
      setCertProvider(record?.cert_provider || "acme");
      form.setFieldsValue({
        name: record?.name || "",
        provider: initial,
        access_key: "",
        access_secret: "",
        api_token: "",
        region: record?.region || "",
        remark: record?.remark || "",
        enabled: record?.enabled || "on",
        cert_provider: record?.cert_provider || "acme",
        cert_endpoint: record?.cert_endpoint || "",
      });
    }
  }, [open, record, providers, form]);

  const current = providers.find((p) => p.value === provider);
  // 证书渠道随厂商收敛：别家云厂商的通道不出现（后端也会再挡一次）
  const channelValues = current?.cert_channels || [];
  const certChannels = certProviders.filter(
    (p) => channelValues.length === 0 || channelValues.includes(p.value),
  );

  const handleOk = async () => {
    const values = await form.validateFields();
    setSubmitting(true);
    try {
      await onSubmit(values);
    } finally {
      setSubmitting(false);
    }
  };

  /** 保存前连通性测试：表单新填的凭据优先，留空时由后端沿用已保存的值 */
  const handleTest = async () => {
    const values = form.getFieldsValue();
    const emptyCredentials =
      !values.access_key && !values.access_secret && !values.api_token;
    if (!isEdit && emptyCredentials) {
      message.warning("请先填写连接凭据再测试");
      return;
    }
    setTesting(true);
    try {
      // 已保存账号按 uuid 传入，后端凭此取已保存凭据（传 id 会因找不到账号被判参数不合法）
      const res = await testDNSAccount({
        uuid: record?.uuid,
        provider: values.provider,
        access_key: values.access_key || "",
        access_secret: values.access_secret || "",
        api_token: values.api_token || "",
        region: values.region || "",
      });
      if (res.ok) {
        message.success(
          `${res.provider} 连接成功（耗时 ${res.latency_ms} ms）`,
        );
      } else {
        message.error(res.message || "连接失败，请检查凭据");
      }
    } catch (err) {
      message.error(reportError(err, "测试连接失败"));
    } finally {
      setTesting(false);
    }
  };

  return (
    <Modal
      title={isEdit ? "编辑 DNS 账号" : "新增 DNS 账号"}
      open={open}
      onCancel={onCancel}
      destroyOnClose
      width={640}
      footer={[
        <Button key="cancel" onClick={onCancel}>
          取消
        </Button>,
        <Button
          key="test"
          icon={<ApiOutlined />}
          loading={testing}
          onClick={handleTest}
        >
          测试连接
        </Button>,
        <Button
          key="submit"
          type="primary"
          loading={submitting}
          onClick={handleOk}
        >
          确定
        </Button>,
      ]}
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        <div className="dns-account-form-row">
          <Form.Item
            label="账号名称"
            name="name"
            rules={[{ required: true, message: "请输入账号名称" }]}
          >
            <Input placeholder="如：阿里云主账号" />
          </Form.Item>
          <Form.Item
            label="DNS 厂商"
            name="provider"
            rules={[{ required: true, message: "请选择厂商" }]}
          >
            <Select
              options={providers.map((p) => ({
                value: p.value,
                label: p.label,
              }))}
              onChange={(v) => {
                setProvider(v);
                // 换厂商就把证书渠道落到该厂商的默认值，避免留下非法组合
                const next = providers.find((p) => p.value === v);
                const fallback = next?.default_cert_channel || "acme";
                setCertProvider(fallback);
                form.setFieldValue("cert_provider", fallback);
                form.setFieldValue("cert_endpoint", "");
              }}
            />
          </Form.Item>
        </div>

        {current?.docs_url && (
          <Typography.Link
            href={current.docs_url}
            target="_blank"
            rel="noreferrer noopener"
            style={{
              display: "inline-flex",
              alignItems: "center",
              gap: 4,
              marginBottom: 12,
            }}
          >
            查看 {current.label} 官方接入说明（如何获取凭据）
            <ExportOutlined />
          </Typography.Link>
        )}

        {current?.need_access_key && (
          <Form.Item
            label="AccessKey / ID"
            name="access_key"
            tooltip="凭据不回传明文；编辑时留空表示沿用已保存的值"
          >
            <Input
              placeholder={
                isEdit && record?.access_key_mask
                  ? `已保存：${record.access_key_mask}（留空不修改）`
                  : current.access_key_hint
              }
            />
          </Form.Item>
        )}
        {current?.need_secret && (
          <Form.Item
            label="AccessKey Secret"
            name="access_secret"
            tooltip="留空表示沿用已保存的密钥；密钥以密文存储，接口不回传明文"
          >
            <Input.Password placeholder={current.secret_hint} />
          </Form.Item>
        )}
        {current?.need_token && (
          <Form.Item
            label="API Token"
            name="api_token"
            tooltip="留空表示沿用已保存的令牌；令牌以密文存储"
          >
            <Input.Password placeholder={current.token_hint} />
          </Form.Item>
        )}
        {current?.need_region && (
          <Form.Item label="地域" name="region">
            <Input placeholder={current.region_hint} />
          </Form.Item>
        )}

        {certChannels.length > 0 && (
          <>
            <Form.Item
              label="证书签发渠道"
              name="cert_provider"
              tooltip="该账号用于证书签发时走的通道：云厂商自有接口由厂商完成校验与签发，网络更稳；ACME 标准协议则按证书上的 CA 目录签发"
            >
              <Select
                value={certProvider}
                onChange={(v) => setCertProvider(v)}
                options={certChannels.map((p) => ({
                  value: p.value,
                  label: p.label,
                }))}
              />
            </Form.Item>
            {certProvider === "custom_acme" && (
              <Form.Item
                label="ACME 目录地址"
                name="cert_endpoint"
                tooltip="自建或代理 ACME 网关的目录地址，避免直连境外 CA"
              >
                <Input placeholder="https://your-acme-gateway/directory" />
              </Form.Item>
            )}
            {certProvider !== "acme" && certProvider !== "custom_acme" && (
              <Alert
                type="success"
                showIcon
                style={{ marginBottom: 12 }}
                message="该账号将走厂商自有证书接口：由厂商后端完成域名校验与签发，不经公网 CA，国内网络下申请异常概率大幅降低"
              />
            )}
          </>
        )}

        <Form.Item label="状态" name="enabled">
          <Select
            options={[
              { value: "on", label: "启用" },
              { value: "off", label: "停用" },
            ]}
          />
        </Form.Item>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>

        <Alert
          type="info"
          showIcon
          message={
            <span className="dns-account-hint">
              凭据用于 DNS 记录管理与证书 DNS-01 验证，请确保只授予 DNS
              相关权限（最小权限原则）。
            </span>
          }
        />
      </Form>
    </Modal>
  );
}
