/**
 * 密码输入框 + 「生成随机密码」按钮。
 *
 * 作为受控表单控件使用，直接放进 `Form.Item name="password"` 即可：
 * 输入时把事件交给 Form（Form 默认从 `target.value` 取值），
 * 点按钮时直接把随机串交给 Form。
 *
 * 按钮只回填输入框，不提交表单；生成的密码同样走字段校验规则。
 */
import { Button, Input, Space } from "antd";
import { SyncOutlined } from "@ant-design/icons";
import type { ChangeEvent } from "react";
import { randomSecret, SECRET_DEFAULT_LENGTH } from "@/utils/secret";

interface PasswordFieldProps {
  /** 当前值（由 antd Form 注入） */
  value?: string;
  /**
   * 值变更（由 antd Form 注入）：输入时是原生事件，点「生成」时是随机串。
   * 两种入参 Form 都能正确取值，故这里的类型是二者的联合。
   */
  onChange?: (value: string | ChangeEvent<HTMLInputElement>) => void;
  /** 生成口令长度（默认 16） */
  length?: number;
  /** 输入框占位文案 */
  placeholder?: string;
  /** 浏览器自动填充提示（默认 new-password，避免填成已保存的旧密码） */
  autoComplete?: string;
  /** 是否禁用输入与生成按钮 */
  disabled?: boolean;
}

export default function PasswordField({
  value,
  onChange,
  length = SECRET_DEFAULT_LENGTH,
  placeholder,
  autoComplete = "new-password",
  disabled,
}: PasswordFieldProps) {
  return (
    <Space.Compact style={{ width: "100%" }}>
      <Input.Password
        value={value}
        onChange={onChange}
        placeholder={placeholder}
        autoComplete={autoComplete}
        disabled={disabled}
      />
      <Button
        icon={<SyncOutlined />}
        title="生成随机密码"
        aria-label="生成随机密码"
        disabled={disabled}
        onClick={() => onChange?.(randomSecret(length))}
      />
    </Space.Compact>
  );
}
