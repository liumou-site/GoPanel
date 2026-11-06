/**
 * 私钥口令展示组件：掩码输入框（可切换明文）+ 复制按钮。
 * 供创建结果面板与密钥详情弹窗复用，保持两处口令交互一致。
 */
import { Button, Input, Space, message } from "antd";
import { CopyOutlined } from "@ant-design/icons";
import { copyToClipboard } from "@/utils/clipboard";

interface Props {
  /** 口令明文（面板已托管） */
  passphrase: string;
  /** 复制提示中的名称（如「口令」「密码」） */
  label?: string;
}

export default function PassphraseValue({ passphrase, label = "口令" }: Props) {
  const copy = async () => {
    const ok = await copyToClipboard(passphrase);
    if (ok) {
      message.success(`${label}已复制`);
    } else {
      message.error("复制失败，请手动选择文本复制");
    }
  };
  return (
    <Space>
      <Input.Password
        readOnly
        value={passphrase}
        visibilityToggle
        className="ssh-mono"
        style={{ width: 220 }}
        autoComplete="off"
      />
      <Button size="small" icon={<CopyOutlined />} onClick={copy}>
        复制
      </Button>
    </Space>
  );
}
