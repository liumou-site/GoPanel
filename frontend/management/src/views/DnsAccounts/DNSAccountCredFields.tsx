/** DNS 账号表单的厂商凭据字段：按厂商所需凭据动态渲染（AccessKey / Secret / Token / 地域）。
 *
 * 从 DNSAccountForm 抽出的原因：该表单单文件逼近 300 行上限（gvt 门禁），
 * 而凭据字段自成一体——渲染条件全部由「当前选中厂商」的 need_* 开关决定，
 * 与弹窗的提交 / 测试连接逻辑无关，拆开后各自都留有余量。
 */
import { Form, Input } from "antd";
import type { DNSProviderItem } from "@/types/dns/account/response";

interface DNSAccountCredFieldsProps {
  provider?: DNSProviderItem; /** 当前选中的厂商（未选中时不渲染任何字段） */
  isEdit: boolean; /** 是否编辑模式（决定凭据占位提示） */
  accessKeyMask?: string; /** 已保存 AccessKey 的掩码（编辑时占位提示） */
}

export default function DNSAccountCredFields({
  provider,
  isEdit,
  accessKeyMask,
}: DNSAccountCredFieldsProps) {
  if (!provider) return null;

  return (
    <>
      {provider.need_access_key && (
        <Form.Item
          label="AccessKey / ID"
          name="access_key"
          tooltip="凭据不回传明文；编辑时留空表示沿用已保存的值"
        >
          <Input
            placeholder={
              isEdit && accessKeyMask
                ? `已保存：${accessKeyMask}（留空不修改）`
                : provider.access_key_hint
            }
          />
        </Form.Item>
      )}
      {provider.need_secret && (
        <Form.Item
          label="AccessKey Secret"
          name="access_secret"
          tooltip="留空表示沿用已保存的密钥；密钥以密文存储，接口不回传明文"
        >
          <Input.Password placeholder={provider.secret_hint} />
        </Form.Item>
      )}
      {provider.need_token && (
        <Form.Item
          label="API Token"
          name="api_token"
          tooltip="留空表示沿用已保存的令牌；令牌以密文存储"
        >
          <Input.Password placeholder={provider.token_hint} />
        </Form.Item>
      )}
      {provider.need_region && (
        <Form.Item label="地域" name="region">
          <Input placeholder={provider.region_hint} />
        </Form.Item>
      )}
    </>
  );
}
