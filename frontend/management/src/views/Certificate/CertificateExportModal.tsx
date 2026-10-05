/** 证书导出弹窗：选择导出格式（PEM 合并 / ZIP 分离 / PFX），PFX 需设置打开密码 */
import { useState } from "react";
import { Form, Input, Modal, Radio } from "antd";
import type { CertificateExportFormat } from "@/api/certificate";
import type { CertificateItem } from "@/types/certificate/response";

interface CertificateExportModalProps {
  open: boolean;
  record: CertificateItem | null;
  onClose: () => void;
  onExport: (
    record: CertificateItem,
    format: CertificateExportFormat,
    password?: string,
  ) => void;
}

/** 格式选项与说明 */
const FORMAT_OPTIONS: {
  value: CertificateExportFormat;
  label: string;
  hint: string;
}[] = [
  {
    value: "pem",
    label: "PEM 合并",
    hint: "证书链 + 私钥合一个 .pem，可再导入本面板或供 Nginx 使用",
  },
  {
    value: "zip",
    label: "ZIP 分离",
    hint: "cert.pem 与 key.pem 分文件的压缩包",
  },
  {
    value: "pfx",
    label: "PFX (PKCS#12)",
    hint: "Windows / IIS 导入用，需设置打开密码",
  },
];

export default function CertificateExportModal({
  open,
  record,
  onClose,
  onExport,
}: CertificateExportModalProps) {
  const [format, setFormat] = useState<CertificateExportFormat>("pem");
  const [password, setPassword] = useState("");

  const close = () => {
    setFormat("pem");
    setPassword("");
    onClose();
  };

  const handleOk = () => {
    if (!record) {
      return;
    }
    onExport(record, format, password || undefined);
    close();
  };

  return (
    <Modal
      title={`导出证书「${record?.name || ""}」`}
      open={open}
      onCancel={close}
      onOk={handleOk}
      okText="导出"
      cancelText="取消"
      destroyOnHidden
      width={480}
    >
      <Form layout="vertical" style={{ marginTop: 8 }}>
        <Form.Item label="导出格式">
          <Radio.Group
            value={format}
            onChange={(e) =>
              setFormat(e.target.value as CertificateExportFormat)
            }
            options={FORMAT_OPTIONS.map((o) => ({
              value: o.value,
              label: o.label,
            }))}
          />
        </Form.Item>
        <Form.Item label="格式说明" style={{ marginBottom: 8 }}>
          <span style={{ color: "var(--text-2)", fontSize: 12 }}>
            {FORMAT_OPTIONS.find((o) => o.value === format)?.hint}
          </span>
        </Form.Item>
        {format === "pfx" && (
          <Form.Item label="PFX 打开密码" required>
            <Input.Password
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="导入 Windows / IIS 时需要该密码"
            />
          </Form.Item>
        )}
      </Form>
    </Modal>
  );
}
