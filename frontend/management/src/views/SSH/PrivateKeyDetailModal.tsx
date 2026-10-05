/**
 * 私钥详情弹窗：两列密钥信息（名称 / 加密方式 / 指纹 / 口令 / 公钥 / 私钥），
 * 公钥与私钥各带复制、下载按钮。从 PrivateKeysTab.tsx 拆出（单文件 ≤ 300 行门禁，ISSUE #41）。
 */
import type { ReactNode } from "react";
import { Button, Modal, Space, Tag, message } from "antd";
import { CopyOutlined, DownloadOutlined } from "@ant-design/icons";
import type { SSHPrivateKeyDetailResult } from "@/types/ssh/response";
import { copyToClipboard } from "@/utils/clipboard";
import { downloadBlob } from "@/utils/format";

/** 算法展示名：ssh-ed25519 → ed25519 */
function keyKind(type: string): string {
  return type.replace(/^ssh-/, "");
}

interface Props {
  detail: SSHPrivateKeyDetailResult | null;
  onClose: () => void;
}

export default function PrivateKeyDetailModal({ detail, onClose }: Props) {
  const copy = async (text: string, label: string) => {
    const ok = await copyToClipboard(text);
    if (ok) {
      message.success(`${label}已复制`);
    } else {
      message.error("复制失败，请手动选择文本复制");
    }
  };

  const download = (text: string, filename: string) => {
    downloadBlob(new Blob([text], { type: "text/plain" }), filename);
  };

  const downloadKey = (d: SSHPrivateKeyDetailResult, pub: boolean) => {
    download(
      pub ? d.public_key : d.private_key,
      d.item.name + (pub ? ".pub" : ""),
    );
  };

  /** 详情弹窗的标签 / 内容行（对齐 1Panel 的密钥信息两列布局） */
  const renderRow = (label: string, content: ReactNode) => (
    <tr key={label}>
      <td className="ssh-keyinfo-label">{label}</td>
      <td className="ssh-keyinfo-value">{content}</td>
    </tr>
  );

  const actionButtons = (pub: boolean, disabled: boolean) => (
    <Space size={4}>
      <Button
        size="small"
        icon={<CopyOutlined />}
        disabled={disabled}
        onClick={async () => {
          if (!detail) return;
          await copy(
            pub ? detail.public_key : detail.private_key,
            pub ? "公钥" : "私钥",
          );
        }}
      >
        复制
      </Button>
      <Button
        size="small"
        icon={<DownloadOutlined />}
        disabled={disabled}
        onClick={() => detail && downloadKey(detail, pub)}
      >
        下载
      </Button>
    </Space>
  );

  return (
    <Modal
      open={detail !== null}
      title={`密钥信息${detail ? `：${detail.item.name}` : ""}`}
      width={640}
      footer={<Button onClick={onClose}>取消</Button>}
      onCancel={onClose}
    >
      {detail && (
        <table className="ssh-keyinfo-table">
          <tbody>
            {renderRow("名称", detail.item.name)}
            {renderRow(
              "加密方式",
              <Tag color="blue">{keyKind(detail.item.type)}</Tag>,
            )}
            {renderRow("指纹", detail.item.fingerprint || "-")}
            {renderRow(
              "密码",
              detail.item.encrypted ? (
                <Tag color="orange">已设置口令（面板不保存口令）</Tag>
              ) : (
                "-"
              ),
            )}
            {renderRow("公钥", actionButtons(true, !detail.public_key))}
            {renderRow("私钥", actionButtons(false, false))}
          </tbody>
        </table>
      )}
    </Modal>
  );
}
