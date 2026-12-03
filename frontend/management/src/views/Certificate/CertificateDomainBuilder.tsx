/** 云平台签发域名配置：选择域名（zone）+ 输入解析值，默认泛域名解析。 */
import { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Form, Input, Select, Space, Typography } from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { getDNSRecordDomains } from "@/api/dns";
import type { CertificateDomainRow } from "@/types/certificate/request";
import {
  buildCertificateDomains,
  normalizeZone,
  rowsFromDomains,
} from "./certificateDomains";
import { reportError } from "@/utils/error";

interface CertificateDomainBuilderProps {
  accountUuid?: string; /** 当前认证账号 UUID（未选择时为空） */
  initialDomains?: string[]; /** 编辑证书时保留的既有域名（无则为空） */
}

interface ZoneOption {
  value: string;
  label: string;
}

export default function CertificateDomainBuilder({
  accountUuid,
  initialDomains,
}: CertificateDomainBuilderProps) {
  const form = Form.useFormInstance();
  const [zones, setZones] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [reload, setReload] = useState(0);
  const loadedAccount = useRef<string | undefined>(undefined);
  const rows = Form.useWatch<CertificateDomainRow[] | undefined>(
    "domain_rows",
    form,
  );
  const preview = useMemo(() => buildCertificateDomains(rows), [rows]);

  useEffect(() => {
    const previous = loadedAccount.current;
    const accountChanged = previous !== undefined && previous !== accountUuid;
    if (accountChanged) {
      form.setFieldValue("domain_rows", []);
    }
    loadedAccount.current = accountUuid;
    if (!accountUuid) {
      setZones([]);
      setError("");
      return;
    }
    let alive = true;
    // 既有域名只在首次加载 / 同一账号重试时保留；切到别的账号后不再可信。
    const preserve =
      previous === undefined || previous === accountUuid
        ? initialDomains || []
        : [];
    setLoading(true);
    setError("");
    getDNSRecordDomains(accountUuid)
      .then((res) => {
        if (!alive) return;
        const list = Array.from(
          new Set((res.domains || []).map(normalizeZone).filter(Boolean)),
        );
        setZones(list);
        if (previous !== accountUuid) {
          const initialRows = rowsFromDomains(list, preserve);
          form.setFieldValue(
            "domain_rows",
            initialRows.length > 0 ? initialRows : [{ zone: ``, record: `*` }],
          );
        }
      })
      .catch((err) => {
        if (!alive) return;
        setZones([]);
        setError(reportError(err, "查询认证账号域名失败"));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [accountUuid, reload, form, initialDomains]);

  const zoneOptions = useMemo<ZoneOption[]>(() => {
    const seen = new Set(zones);
    const out = zones.map((zone) => ({ value: zone, label: zone }));
    for (const row of rows || []) {
      const zone = normalizeZone(row.zone || "");
      if (zone && !seen.has(zone)) {
        seen.add(zone);
        out.push({ value: zone, label: `${zone}（当前证书）` });
      }
    }
    return out;
  }, [zones, rows]);

  return (
    <Form.Item
      label="申请域名"
      required
      tooltip="先选择域名，再填写解析值；解析值默认 *（泛域名），也可输入 www、api 等主机记录；@ 表示根域名。实际申请域名会显示在下方。"
    >
      <Form.List
        name="domain_rows"
        rules={[
          {
            validator: async (_, value?: CertificateDomainRow[]) => {
              if (!accountUuid) return;
              if (!value || value.length === 0) {
                throw new Error("请至少配置一个申请域名");
              }
            },
          },
        ]}
      >
        {(fields, { add, remove }, { errors }) => (
          <>
            {fields.length > 0 && (
              <div
                style={{
                  display: "flex",
                  gap: 8,
                  marginBottom: 4,
                  paddingRight: 32,
                }}
              >
                <Typography.Text type="secondary" style={{ flex: 1 }}>
                  域名
                </Typography.Text>
                <Typography.Text type="secondary" style={{ width: 190 }}>
                  解析值（默认 * 泛域名）
                </Typography.Text>
              </div>
            )}
            {fields.map((field) => (
              <Space
                key={field.key}
                align="start"
                style={{ display: "flex", marginBottom: 8 }}
              >
                <Form.Item
                  {...field}
                  name={[field.name, "zone"]}
                  rules={[{ required: true, message: "请选择域名" }]}
                  style={{ flex: 1, minWidth: 240, marginBottom: 0 }}
                >
                  <Select
                    getPopupContainer={() => document.body}
                    placeholder="选择域名"
                    loading={loading}
                    disabled={!accountUuid || loading}
                    options={zoneOptions}
                    showSearch
                    optionFilterProp="label"
                    notFoundContent={
                      loading ? "正在查询账号域名…" : "该账号下没有可用域名"
                    }
                  />
                </Form.Item>
                <Form.Item
                  {...field}
                  name={[field.name, "record"]}
                  rules={[
                    {
                      validator: async (_, value?: string) => {
                        if (!value || !value.trim()) {
                          throw new Error("请输入解析值");
                        }
                      },
                    },
                  ]}
                  style={{ width: 190, marginBottom: 0 }}
                >
                  <Input placeholder="解析值，如 www；默认 *（@ 根域名）" />
                </Form.Item>
                <Button
                  type="text"
                  danger
                  icon={<DeleteOutlined />}
                  aria-label="删除该域名"
                  onClick={() => remove(field.name)}
                />
              </Space>
            ))}
            {errors.length > 0 && (
              <Alert
                type="error"
                showIcon
                style={{ marginBottom: 8 }}
                title={errors[0]}
              />
            )}
            <Space direction="vertical" size={4} style={{ width: "100%" }}>
              <Button
                type="dashed"
                icon={<PlusOutlined />}
                onClick={() =>
                  add({
                    zone: zones[0] || "",
                    record: `*`,
                  })
                }
                disabled={!accountUuid || loading}
              >
                添加域名
              </Button>
              <Typography.Text type="secondary">
                实际申请：{preview.length > 0 ? preview.join("、") : "待配置"}
              </Typography.Text>
            </Space>
            {error && (
              <Alert
                type="error"
                showIcon
                style={{ marginTop: 8 }}
                title={error}
                action={
                  <Button size="small" onClick={() => setReload((v) => v + 1)}>
                    重试
                  </Button>
                }
              />
            )}
          </>
        )}
      </Form.List>
    </Form.Item>
  );
}
