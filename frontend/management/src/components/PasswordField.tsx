/**
 * 密码输入框 + 「生成随机密码」按钮。
 *
 * 作为受控表单控件使用，直接放进 `Form.Item name="password"` 即可：
 * 输入时把事件交给 Form，点按钮时用「类事件对象」把随机串交给 Form。
 *
 * 按钮只回填输入框，不提交表单；生成的密码同样走字段校验规则。
 * 生成后会临时把掩码切为明文（8 秒后自动恢复）并给出提示——安装向导里
 * 数据库密码本就预填了同长度的随机串，掩码下再生成一次用户完全看不出变化，
 * 会误以为「按钮点了没效果」。
 */
import { App, Button, Input, Space } from "antd";
import { SyncOutlined } from "@ant-design/icons";
import { useEffect, useRef, useState } from "react";
import type { ChangeEvent } from "react";
import { randomSecret, SECRET_DEFAULT_LENGTH } from "@/utils/secret";

/** 生成后的明文展示时长（毫秒） */
const GENERATED_REVEAL_MS = 8000;

interface PasswordFieldProps {
  /** 当前值（由 antd Form 注入） */
  value?: string;
  /**
   * 值变更（由 antd Form 注入）：输入时是原生事件，点「生成」时是带 target.value
   * 的等价事件对象。两种入参 Form 默认取值与自定义 getValueFromEvent 都能识别。
   */
  onChange?: (value: ChangeEvent<HTMLInputElement>) => void;
  /** 生成口令长度（默认 16；优先于 minLength / maxLength） */
  length?: number;
  /** 密码最小长度（按字节；商店参数约束） */
  minLength?: number;
  /** 密码最大长度（按字节；商店参数约束） */
  maxLength?: number;
  /** 生成字符集（alphanumeric / letters / digits / hex / base64） */
  charset?: string;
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
  length,
  minLength,
  maxLength,
  charset,
  placeholder,
  autoComplete = "new-password",
  disabled,
}: PasswordFieldProps) {
  const { message } = App.useApp();
  const [revealed, setRevealed] = useState(false);
  const hideTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (hideTimer.current) clearTimeout(hideTimer.current);
    },
    [],
  );

  const clearHideTimer = () => {
    if (hideTimer.current) {
      clearTimeout(hideTimer.current);
      hideTimer.current = null;
    }
  };

  const generatedLength =
    length ??
    (maxLength && maxLength > 0
      ? maxLength
      : Math.max(minLength ?? 0, SECRET_DEFAULT_LENGTH));

  const generate = () => {
    const secret = randomSecret(generatedLength, charset);
    onChange?.({
      target: { value: secret },
    } as unknown as ChangeEvent<HTMLInputElement>);
    setRevealed(true);
    clearHideTimer();
    hideTimer.current = setTimeout(
      () => setRevealed(false),
      GENERATED_REVEAL_MS,
    );
    message.success(
      `已生成 ${generatedLength} 位随机密码，临时显示 8 秒，可直接复制`,
    );
  };

  return (
    <Space.Compact style={{ width: "100%" }}>
      <Input.Password
        value={value}
        onChange={onChange}
        placeholder={placeholder}
        autoComplete={autoComplete}
        maxLength={maxLength}
        disabled={disabled}
        visibilityToggle={{
          visible: revealed,
          onVisibleChange: (visible) => {
            // 用户手动收起时取消自动隐藏计时，避免刚点完又被定时器抢一次
            if (!visible) clearHideTimer();
            setRevealed(visible);
          },
        }}
      />
      <Button
        icon={<SyncOutlined />}
        title="生成随机密码（生成后临时显示 8 秒）"
        aria-label="生成随机密码"
        disabled={disabled}
        onClick={generate}
      />
    </Space.Compact>
  );
}
