/**
 * 创建私钥成功后的结果面板（密码状态 + 公钥/私钥复制下载）。
 * 从 CreatePrivateKeyModal.tsx 拆出（单文件 ≤ 300 行门禁）。
 */
import { Alert, Button, Space, Tag } from "antd";
import { CopyOutlined, DownloadOutlined } from "@ant-design/icons";
import type { SSHPrivateKeyCreateResult } from "@/types/ssh/response";

interface Props {
  created: SSHPrivateKeyCreateResult;
  createdPass: string;
  onCopy: (text: string, label: string) => void;
  onDownload: (text: string, filename: string) => void;
}

export default function CreatePrivateKeyResult({
  created,
  createdPass,
  onCopy,
  onDownload,
}: Props) {
  return (
    <>
      <Alert
        type="success"
        showIcon
        className="ssh-alert"
        message="私钥已保存"
        description={`私钥已保存到 ${created.item.path}，默认不展示密钥内容，可通过复制 / 下载按钮备份；请务必备份一份到本地。`}
      />
      <table className="ssh-keyinfo-table">
        <tbody>
          <tr>
            <td className="ssh-keyinfo-label">密码</td>
            <td className="ssh-keyinfo-value">
              {createdPass ? (
                <Tag color="orange">已设置口令（请妥善保存口令）</Tag>
              ) : (
                "-"
              )}
            </td>
          </tr>
          <tr>
            <td className="ssh-keyinfo-label">公钥</td>
            <td className="ssh-keyinfo-value">
              <Space size={4}>
                <Button
                  size="small"
                  icon={<CopyOutlined />}
                  onClick={() => onCopy(created.key.public_key, "公钥")}
                >
                  复制
                </Button>
                <Button
                  size="small"
                  icon={<DownloadOutlined />}
                  onClick={() =>
                    onDownload(
                      created.key.public_key,
                      `${created.item.name}.pub`,
                    )
                  }
                >
                  下载
                </Button>
              </Space>
            </td>
          </tr>
          <tr>
            <td className="ssh-keyinfo-label">私钥</td>
            <td className="ssh-keyinfo-value">
              <Space size={4}>
                <Button
                  size="small"
                  icon={<CopyOutlined />}
                  onClick={() => onCopy(created.key.private_key, "私钥")}
                >
                  复制
                </Button>
                <Button
                  size="small"
                  icon={<DownloadOutlined />}
                  onClick={() =>
                    onDownload(created.key.private_key, created.item.name)
                  }
                >
                  下载
                </Button>
              </Space>
            </td>
          </tr>
        </tbody>
      </table>
    </>
  );
}
