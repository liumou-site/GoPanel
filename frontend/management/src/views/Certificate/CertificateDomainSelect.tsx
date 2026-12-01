/** 云平台签发域名选择：只列出所选认证账号在云厂商侧已有的域名 */
import { useEffect, useRef, useState } from "react";
import { Alert, Button, Form, Select } from "antd";
import { getDNSRecordDomains } from "@/api/dns";
import { reportError } from "@/utils/error";

interface CertificateDomainSelectProps {
  accountUuid?: string; /** 当前认证账号 UUID（未选择时为空） */
  initialDomains?: string[]; /** 编辑证书时保留的既有域名（无则为空） */
}

interface DomainOption {
  value: string;
  label: string;
}

/** 账号域名 → 可选项：根域名 + 对应通配符，既有证书域名为编辑保留 */
function domainOptions(domains: string[], initial: string[]): DomainOption[] {
  const seen = new Set<string>();
  const rows: DomainOption[] = [];
  const add = (value: string, label: string) => {
    if (!value || seen.has(value)) return;
    seen.add(value);
    rows.push({ value, label });
  };
  for (const raw of domains) {
    const zone = raw.trim().replace(/^\*\./, "");
    if (!zone) continue;
    add(zone, zone);
    add(`*.${zone}`, `*.${zone}（通配符）`);
  }
  for (const raw of initial) {
    const value = raw.trim();
    if (value) add(value, `${value}（当前证书）`);
  }
  return rows;
}

export default function CertificateDomainSelect({
  accountUuid,
  initialDomains,
}: CertificateDomainSelectProps) {
  const form = Form.useFormInstance();
  const [options, setOptions] = useState<DomainOption[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [reload, setReload] = useState(0);
  const loadedAccount = useRef<string | undefined>(undefined);

  useEffect(() => {
    // 账号切换后旧的域名选择不再可信；首次挂载保留编辑中的既有域名。
    const previous = loadedAccount.current;
    if (previous !== undefined && previous !== accountUuid) {
      form.setFieldValue("domains", []);
    }
    loadedAccount.current = accountUuid;
    if (!accountUuid) {
      setOptions([]);
      setError("");
      return;
    }
    let alive = true;
    // 既有域名只在首次加载 / 同一账号重试时作为保留项；切到别的账号后
    // 它们不属于新账号，不能继续混进候选。
    const preserve =
      previous === undefined || previous === accountUuid
        ? initialDomains || []
        : [];
    setLoading(true);
    setError("");
    getDNSRecordDomains(accountUuid)
      .then((res) => {
        if (!alive) return;
        setOptions(domainOptions(res.domains || [], preserve));
      })
      .catch((err) => {
        if (!alive) return;
        setOptions(domainOptions([], preserve));
        setError(reportError(err, "查询认证账号域名失败"));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [accountUuid, reload, form, initialDomains]);

  return (
    <Form.Item
      label="覆盖域名"
      name="domains"
      rules={[{ required: true, message: "请选择该账号下已有的域名" }]}
      tooltip="只列出所选认证账号在云平台已有（已托管）的域名；通配符由根域名派生，签发时按账号凭据完成 DNS-01 验证"
      extra={
        error ? (
          <Alert
            type="error"
            showIcon
            title={error}
            action={
              <Button size="small" onClick={() => setReload((v) => v + 1)}>
                重试
              </Button>
            }
          />
        ) : undefined
      }
    >
      <Select
        mode="multiple"
        getPopupContainer={() => document.body}
        placeholder="请选择认证账号下已有的域名"
        loading={loading}
        disabled={!accountUuid || loading}
        options={options}
        optionFilterProp="label"
        notFoundContent={loading ? "正在查询账号域名…" : "该账号下没有可用域名"}
        className="cert-form-domains"
      />
    </Form.Item>
  );
}
