/** 网站 SSL 字段（自 ProxyFormFields.tsx 拆分）：启用开关、Caddy 自动签发、证书引用 */
import { useEffect } from "react";
import { Alert, Form, Select, Switch } from "antd";
import type { FormInstance } from "antd";
import type { ProxyFormData } from "@/types/manager/network/request";
import type { CertificateItem } from "@/types/certificate/response";

/** SSL 开关：后端 ssl_enabled / ssl_auto 是 on/off 字符串，Switch 不能直接当 boolean 用 */
export function SSLEnabledSwitch({
  value,
  onChange,
  disabled,
}: {
  value?: string;
  onChange?: (value: string) => void;
  disabled?: boolean;
}) {
  return (
    <Switch
      checkedChildren="开启"
      unCheckedChildren="关闭"
      disabled={disabled}
      checked={value === "on"}
      onChange={(checked) => onChange?.(checked ? "on" : "off")}
    />
  );
}

interface ProxySslFieldsProps {
  form: FormInstance<ProxyFormData>; /** 父组件传入的表单实例（必填） */
  certOptions: CertificateItem[]; /** 可选证书列表（必填） */
  targetIsCaddy: boolean; /** 部署目标是否为 Caddy（决定自动签发是否可用，必填） */
}

export default function ProxySslFields({
  form,
  certOptions,
  targetIsCaddy,
}: ProxySslFieldsProps) {
  const sslEnabled = Form.useWatch("ssl_enabled", form) === "on";
  const sslAuto = Form.useWatch("ssl_auto", form) === "on";

  // 自动签发与引用证书互斥：开启自动签发时清空证书引用；目标非 Caddy 时强制关闭自动签发
  useEffect(() => {
    if (!sslEnabled) return;
    if (sslAuto && form.getFieldValue("ssl_cert_uuid")) {
      form.setFieldValue("ssl_cert_uuid", undefined);
    }
    if (sslAuto && !targetIsCaddy) {
      form.setFieldValue("ssl_auto", "off");
    }
  }, [sslEnabled, sslAuto, targetIsCaddy, form]);

  return (
    <>
      <Form.Item label="启用 SSL" name="ssl_enabled">
        <SSLEnabledSwitch />
      </Form.Item>
      {sslEnabled && (
        <>
          <Form.Item
            label="Caddy 自动签发"
            name="ssl_auto"
            tooltip="开启后由 Caddy 按站点域名自动申请并续期公网证书（ACME）。需填写域名且部署目标为 Caddy；容器形态需保证 80/443 端口可被公网访问以完成验证。"
          >
            <SSLEnabledSwitch disabled={!targetIsCaddy} />
          </Form.Item>
          {sslAuto ? (
            <Form.Item>
              <Alert
                type="info"
                showIcon
                message="自动签发已开启：Caddy 将按域名自动申请并续期公网证书，无需引用面板证书。请确保已填写域名，且 80/443 端口可被公网访问。"
              />
            </Form.Item>
          ) : (
            <Form.Item
              label="引用托管证书"
              name="ssl_cert_uuid"
              tooltip="在「SSL 证书」页签发自签证书后在此引用；不引用时 Caddy 使用内置 CA 自签（浏览器会提示不受信任）"
            >
              <Select
                allowClear
                placeholder="不引用（使用 Caddy 内置自签）"
                options={certOptions.map((c) => ({
                  value: c.uuid,
                  label: `${c.name}（${(c.domains || []).join(", ")}）${
                    c.expired ? " · 已过期" : ""
                  }`,
                }))}
              />
            </Form.Item>
          )}
        </>
      )}
    </>
  );
}
