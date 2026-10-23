/**
 * 宿主机终端安全码设置
 *
 * 安全码是 IP 白名单之外的**可选**准入方式：来源 IP 不在白名单内时，
 * 校验通过即可打开宿主机终端（等价 root Shell），30 分钟内免重复输入。
 *
 * 三条硬规则（后端强制，这里只做提示与表单）：
 * - 未设置安全码时终端强制走 IP 白名单（本卡片在非白名单来源下只读）；
 * - 首次设置要求来源 IP 在白名单内，否则白名单会被「先设码再绕行」击穿；
 * - 修改必须携带旧安全码；忘记旧码只能用宿主机命令行 `-rsc` 重置。
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Input,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { LockOutlined } from "@ant-design/icons";
import { setTerminalSecurity } from "@/api/ssh_terminal";
import type { SSHTerminalSecurity } from "@/types/ssh/terminal";
import { reportError } from "@/utils/error";

interface Props {
  /** 安全码状态（未加载完成时为 null） */
  security: SSHTerminalSecurity | null;
  /** 当前来源 IP 是否在终端白名单内（首次设置的前置条件） */
  ipAllowed: boolean;
  /** 保存成功后回调（父组件重新拉取状态） */
  onChanged?: () => void;
  style?: React.CSSProperties;
}

export default function TerminalSecurityCard({
  security,
  ipAllowed,
  onChanged,
  style,
}: Props) {
  const [code, setCode] = useState("");
  const [oldCode, setOldCode] = useState("");
  const [saving, setSaving] = useState(false);

  const hasCode = !!security?.has_code;
  // 首次设置（还没有安全码）要求来源 IP 在白名单内
  const locked = !hasCode && !ipAllowed;

  const save = async () => {
    if (code.trim().length < 4) {
      message.warning("安全码长度需为 4-64 位");
      return;
    }
    if (hasCode && !oldCode.trim()) {
      message.warning("修改安全码需要先填写当前安全码");
      return;
    }
    setSaving(true);
    try {
      await setTerminalSecurity({
        code: code.trim(),
        old_code: hasCode ? oldCode.trim() : undefined,
      });
      message.success(hasCode ? "安全码已更新" : "安全码已设置");
      setCode("");
      setOldCode("");
      onChanged?.();
    } catch (err) {
      message.error(reportError(err, "保存安全码失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card
      size="small"
      title={
        <Space>
          <LockOutlined />
          终端安全码
          {hasCode ? <Tag color="green">已启用</Tag> : <Tag>未设置</Tag>}
        </Space>
      }
      style={style}
    >
      <Typography.Paragraph type="secondary" style={{ marginBottom: 12 }}>
        安全码是 IP 白名单之外的可选准入方式：来源 IP 不在白名单内时，输入安全码
        即可打开宿主机终端（每次校验通过后 30 分钟内免重复输入）。
        未设置安全码时终端只认 IP 白名单。
      </Typography.Paragraph>

      {locked ? (
        <Alert
          type="info"
          showIcon
          message="首次设置需要在白名单来源上操作"
          description={
            <span>
              为避免「先设码再绕行」，首次设置要求当前 IP 已在{" "}
              <Typography.Text code>[terminal] allow_ips</Typography.Text>{" "}
              内；也可以登录宿主机执行{" "}
              <Typography.Text code>
                gopanel -rsc=&lt;新安全码&gt;
              </Typography.Text>{" "}
              直接设置。
            </span>
          }
        />
      ) : (
        <Space direction="vertical" style={{ width: "100%" }} size={8}>
          {hasCode && (
            <Input.Password
              value={oldCode}
              onChange={(e) => setOldCode(e.target.value)}
              placeholder="当前安全码（修改时必填）"
              autoComplete="off"
            />
          )}
          <Input.Password
            value={code}
            onChange={(e) => setCode(e.target.value)}
            placeholder={hasCode ? "新安全码（4-64 位）" : "安全码（4-64 位）"}
            autoComplete="new-password"
          />
          <Space>
            <Button type="primary" loading={saving} onClick={save}>
              {hasCode ? "更新安全码" : "设置安全码"}
            </Button>
            <Typography.Text type="secondary">
              只保存加盐摘要，无法找回；忘记时用命令行{" "}
              <Typography.Text code>-rsc</Typography.Text> 重置。
            </Typography.Text>
          </Space>
        </Space>
      )}
    </Card>
  );
}
