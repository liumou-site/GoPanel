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

/**
 * SSL 配置：启用开关是唯一的 HTTPS 开关（不再单独维护“协议”字段）。
 *
 * 证书口径：
 *   - nginx / openresty：启用 SSL 必须引用托管证书；
 *   - Caddy：可开启 ACME 自动签发代替证书；未开启自动签发时同样必须选择证书。
 * 因此“自动签发”只在 Caddy 目标下出现，其它引擎不会看到 Caddy 专属配置。
 */
export default function ProxySslFields({
  form,
  certOptions,
  targetIsCaddy,
}: ProxySslFieldsProps) {
  const sslEnabled = Form.useWatch("ssl_enabled", form) === "on";
  const sslAuto = Form.useWatch("ssl_auto", form) === "on";
  const certRequired = sslEnabled && (!targetIsCaddy || !sslAuto);

  // 自动签发与引用证书互斥；目标不是 Caddy 时强制关闭自动签发，
  // 避免切换部署服务后残留 Caddy 专属配置。
  useEffect(() => {
    if (sslAuto && form.getFieldValue("ssl_cert_uuid")) {
      form.setFieldValue("ssl_cert_uuid", undefined);
    }
    if (!targetIsCaddy && sslAuto) {
      form.setFieldValue("ssl_auto", "off");
    }
  }, [sslAuto, targetIsCaddy, form]);

  return (
    <>
      <Form.Item
        label="启用 SSL"
        name="ssl_enabled"
        tooltip="开启后按 HTTPS 监听；nginx / openresty 必须选择托管证书，Caddy 可开启自动签发代替证书"
      >
        <SSLEnabledSwitch />
      </Form.Item>
      {sslEnabled && (
        <>
          {targetIsCaddy && (
            <Form.Item
              label="自动签发（ACME）"
              name="ssl_auto"
              tooltip="开启后由 Caddy 按站点域名自动申请并续期公网证书。需填写域名，且 80/443 端口可被公网访问以完成验证。"
            >
              <SSLEnabledSwitch />
            </Form.Item>
          )}
          {targetIsCaddy && sslAuto ? (
            <Form.Item>
              <Alert
                type="info"
                showIcon
                message="自动签发已开启：Caddy 将按域名自动申请并续期公网证书，无需引用面板证书。请确保已填写域名，且 80/443 端口可被公网访问。"
              />
            </Form.Item>
          ) : (
            <>
              <Form.Item
                label="引用托管证书"
                name="ssl_cert_uuid"
                rules={[
                  {
                    required: certRequired,
                    message: targetIsCaddy
                      ? "请选择证书，或开启自动签发"
                      : "启用 SSL 时必须选择证书",
                  },
                ]}
                tooltip="在「SSL 证书」页签发或上传证书后在此引用；启用 SSL 时证书为必选项。"
              >
                <Select
                  allowClear
                  placeholder={
                    targetIsCaddy ? "请选择证书，或开启自动签发" : "请选择证书"
                  }
                  options={certOptions.map((c) => ({
                    value: c.uuid,
                    label: `${c.name}（${(c.domains || []).join(", ")}）${
                      c.expired ? " · 已过期" : ""
                    }`,
                  }))}
                />
              </Form.Item>
              {certOptions.length === 0 && (
                <Alert
                  type="warning"
                  showIcon
                  style={{ marginBottom: 16 }}
                  message="暂无可用证书，请先到「SSL 证书」页签发或上传证书后再启用 SSL。"
                />
              )}
            </>
          )}
        </>
      )}
    </>
  );
}
