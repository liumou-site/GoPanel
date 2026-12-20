/** SSL 证书签发/编辑表单 Modal：支持私有 CA 自签与云平台（ACME）自动签发 */
import { useEffect, useState } from "react";
import { Alert, Button, Col, Form, Input, Modal, Row, Select, Tag } from "antd";
import { DownloadOutlined } from "@ant-design/icons";
import CertificateAcmeFields from "./CertificateAcmeFields";
import { buildCertificateDomains } from "./certificateDomains";
import { filterCAsForAccount } from "./certificateChannel";
import { downloadCACert, getCertificateCAs } from "@/api/certificate";
import type { ACMECAItem, CertificateItem } from "@/types/certificate/response";
import type { CertificateFormData } from "@/types/certificate/request";
import { getDNSAccountList } from "@/api/dns_account";
import type { DNSAccountItem } from "@/types/dns/account/response";
import { downloadBlob } from "@/utils/format";
import "./certificate.css";

interface CertificateFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record?: CertificateItem | null; /** 编辑时的证书记录（可选，新增时为 null） */
  isEdit: boolean; /** 是否为编辑模式（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    data: CertificateFormData & { source: string },
  ) => Promise<void>; /** 提交回调（必填） */
}

export default function CertificateForm({
  open,
  record,
  isEdit,
  onCancel,
  onSubmit,
}: CertificateFormProps) {
  const [form] = Form.useForm<CertificateFormData>();
  const [submitting, setSubmitting] = useState(false);
  const [source, setSource] = useState<string>("internal");
  const [cas, setCas] = useState<ACMECAItem[]>([]);
  const [accounts, setAccounts] = useState<DNSAccountItem[]>([]);
  const [ca, setCa] = useState<string>("letsencrypt");
  const [accountUuid, setAccountUuid] = useState<string | undefined>(undefined);

  useEffect(() => {
    if (!open) return;
    const initialSource = record?.source || "internal";
    setSource(initialSource);
    setCa(record?.ca || "letsencrypt");
    setAccountUuid(record?.dns_account_uuid || undefined);
    form.setFieldsValue({
      name: record?.name || "",
      domains: record?.domains || [],
      domain_rows: [],
      key_type: record?.key_type || "2048",
      auto_renew: record?.auto_renew || "on",
      expire_years: record?.expire_years || 1,
      remark: record?.remark || "",
      ca: record?.ca || "letsencrypt",
      ca_endpoint: record?.ca_endpoint || "",
      dns_account_uuid: record?.dns_account_uuid || undefined,
      acme_email: record?.acme_email || "",
    });
  }, [open, record, form]);

  useEffect(() => {
    getCertificateCAs()
      .then((res) => setCas(res.list || []))
      .catch(() => setCas([]));
    getDNSAccountList({ page: 1, size: 100 })
      .then((res) => setAccounts(res.items || []))
      .catch(() => setAccounts([]));
  }, []);

  /** 账号/CA 联动：官方 CA 始终可用；云厂商通道按账号收敛，非法则切默认并清空域名 */
  const handleAccountChange = (uuid: string) => {
    const next = uuid || undefined;
    setAccountUuid(next);
    form.setFieldValue("dns_account_uuid", next);
    form.setFieldValue("domains", []);
    form.setFieldValue("domain_rows", []);
    const account = accounts.find((a) => a.uuid === next);
    if (!account) return;
    const legal = filterCAsForAccount(cas, account.cert_provider);
    if (!legal.some((c) => c.value === ca)) {
      const fallback = legal[0];
      if (fallback) {
        setCa(fallback.value);
        form.setFieldValue("ca", fallback.value);
        form.setFieldValue("ca_endpoint", "");
      }
    }
  };

  /** 切换证书来源时清掉另一分支的认证信息，避免把云平台域名带进自签证书 */
  const handleSourceChange = (next: string) => {
    setSource(next);
    setAccountUuid(undefined);
    setCa("letsencrypt");
    form.setFieldsValue({
      dns_account_uuid: undefined,
      domains: [],
      domain_rows: [],
      ca: "letsencrypt",
      ca_endpoint: "",
    });
  };

  const handleOk = async () => {
    const values = await form.validateFields();
    const { domain_rows, ...rest } = values;
    const payload: CertificateFormData & { source: string } = {
      ...rest,
      source,
    };
    if (source === "acme") {
      // 「域名 + 解析值」在提交时拼成实际证书域名，后端无需感知表单中间态。
      payload.domains = buildCertificateDomains(domain_rows);
    }
    setSubmitting(true);
    try {
      await onSubmit(payload);
    } finally {
      setSubmitting(false);
    }
  };

  const isEditACME = isEdit && record?.source === "acme";

  return (
    <Modal
      title={isEdit ? "编辑证书" : "签发证书"}
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      destroyOnHidden
      centered
      rootClassName="cert-form-modal"
      width={680}
      styles={{
        body: { maxHeight: "calc(100vh - 220px)", overflowY: "auto" },
      }}
      confirmLoading={submitting}
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        <Form.Item
          label="证书来源"
          name="source"
          tooltip="私有 CA 面向内网站点；云平台签发可自动续期，适合对外站点"
        >
          <Select
            disabled={isEdit}
            value={source}
            onChange={handleSourceChange}
            options={[
              { value: "internal", label: "面板私有 CA 自签（内网站点）" },
              {
                value: "acme",
                label: "云平台自动签发（ACME / Let's Encrypt）",
              },
            ]}
          />
        </Form.Item>
        <Form.Item
          label="证书名称"
          name="name"
          rules={[{ required: true, message: "请输入证书名称" }]}
          tooltip="同一份证书可被多个反向代理站点引用，名称需唯一"
        >
          <Input placeholder="如：blog.example.com" />
        </Form.Item>
        {source === "internal" && (
          <Form.Item
            label="覆盖域名"
            name="domains"
            rules={[{ required: true, message: "请至少填写一个域名" }]}
            tooltip="支持通配符（*.example.com）与 IP；未填写域名时以证书名称作为域名"
          >
            <Select
              mode="tags"
              className="cert-form-domains"
              placeholder="输入域名后回车，如 example.com / *.example.com"
              tokenSeparators={[",", " ", ";"]}
              options={(record?.domains || []).map((d) => ({ value: d }))}
            />
          </Form.Item>
        )}

        {source === "internal" && !isEdit && (
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            title="私有 CA 自签证书"
            description={
              <div>
                <p>
                  使用面板内置私有 CA
                  签发，适合内网站点。签发后需将根证书导入客户端信任区：
                </p>
                <Button
                  size="small"
                  icon={<DownloadOutlined />}
                  onClick={async () => {
                    const blob = await downloadCACert();
                    downloadBlob(blob, "gopanel-ca.crt");
                  }}
                >
                  下载私有根证书
                </Button>
              </div>
            }
          />
        )}
        {source === "acme" && (
          <CertificateAcmeFields
            cas={cas}
            accounts={accounts}
            ca={ca}
            accountUuid={accountUuid}
            initialDomains={
              isEditACME && accountUuid === record?.dns_account_uuid
                ? record?.domains
                : undefined
            }
            onCAChange={setCa}
            onAccountChange={handleAccountChange}
          />
        )}

        <Row gutter={16}>
          {source === "internal" && (
            <Col span={8}>
              <Form.Item label="密钥位数" name="key_type">
                <Select
                  options={[
                    { value: "2048", label: "RSA 2048（推荐）" },
                    { value: "3072", label: "RSA 3072" },
                    { value: "4096", label: "RSA 4096（更慢）" },
                  ]}
                />
              </Form.Item>
            </Col>
          )}
          {source === "internal" && (
            <Col span={8}>
              <Form.Item
                label="有效期（年）"
                name="expire_years"
                tooltip="自签证书有效期，1~10 年"
              >
                <Select
                  options={[
                    { value: 1, label: "1 年" },
                    { value: 2, label: "2 年" },
                    { value: 3, label: "3 年" },
                    { value: 5, label: "5 年" },
                    { value: 10, label: "10 年" },
                  ]}
                />
              </Form.Item>
            </Col>
          )}
          <Col span={source === "internal" ? 8 : 24}>
            <Form.Item
              label={source === "acme" ? "自动续签" : "一键续期"}
              name="auto_renew"
            >
              <Select
                options={
                  source === "acme"
                    ? [
                        { value: "on", label: "到期自动续签" },
                        { value: "off", label: "仅手动续期" },
                      ]
                    : [
                        { value: "on", label: "允许一键续期" },
                        { value: "off", label: "仅手工续期" },
                      ]
                }
              />
            </Form.Item>
          </Col>
        </Row>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>
        {isEditACME && (
          <Alert
            type="warning"
            showIcon
            title="云平台证书修改 CA、DNS 账号或申请域名后，请点击列表中的「续期」重新签发才会生效"
          />
        )}
        {isEdit && record?.self_signed && (
          <Tag color="blue">修改覆盖域名后会自动用私有 CA 重新签发证书</Tag>
        )}
      </Form>
    </Modal>
  );
}
