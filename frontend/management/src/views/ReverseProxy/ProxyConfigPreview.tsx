/** 网站配置预览 Modal：支持 NGINX / Caddy 类型切换与配置下载 */
import { useEffect, useState } from "react";
import { Button, Modal, Segmented, message } from "antd";
import { DownloadOutlined } from "@ant-design/icons";
import { getProxyConfig } from "@/api/proxy";
import type { ProxyItem } from "@/types/manager/network/proxy";
import { reportError } from "@/utils/error";

interface ProxyConfigPreviewProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record: ProxyItem | null; /** 网站记录（必填，null 表示未选中） */
  /** 默认服务类型（nginx / caddy），作为首次打开时的选中类型 */
  defaultType: string;
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function ProxyConfigPreview({
  open,
  record,
  defaultType,
  onClose,
}: ProxyConfigPreviewProps) {
  const [type, setType] = useState<string>(
    defaultType === "caddy" ? "caddy" : "nginx",
  );
  const [content, setContent] = useState("");
  const [filename, setFilename] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (open && record) {
      const initial = defaultType === "caddy" ? "caddy" : "nginx";
      setType(initial);
      loadConfig(record.uuid, initial);
    }
  }, [open, record, defaultType]);

  const loadConfig = async (uuid: string, kind: string) => {
    setLoading(true);
    try {
      const res = await getProxyConfig(uuid, kind);
      setContent(res.content || "");
      setFilename(res.filename || `${kind}.conf`);
    } catch (err) {
      message.error(reportError(err, "加载网站配置失败"));
    } finally {
      setLoading(false);
    }
  };

  const handleTypeChange = (value: string | number) => {
    const kind = String(value);
    setType(kind);
    if (record) loadConfig(record.uuid, kind);
  };

  const handleDownload = () => {
    const blob = new Blob([content], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename || "site.conf";
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Modal
      title={`网站配置预览${record ? ` - ${record.name}` : ""}`}
      open={open}
      onCancel={onClose}
      footer={
        <div style={{ display: "flex", justifyContent: "space-between" }}>
          <Segmented
            value={type}
            onChange={handleTypeChange}
            options={[
              { label: "NGINX", value: "nginx" },
              { label: "OpenResty", value: "openresty" },
              { label: "Caddy", value: "caddy" },
            ]}
          />
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            onClick={handleDownload}
            disabled={!content}
          >
            下载配置
          </Button>
        </div>
      }
      width={720}
    >
      <pre
        style={{
          margin: 0,
          padding: 12,
          maxHeight: 480,
          overflow: "auto",
          background: "rgba(127, 127, 127, 0.12)",
          border: "1px solid rgba(128, 128, 128, 0.25)",
          borderRadius: 8,
          fontSize: 12,
          lineHeight: 1.6,
          whiteSpace: "pre",
          fontFamily: "'JetBrains Mono', Consolas, 'Courier New', monospace",
        }}
      >
        {loading ? "加载中…" : content || "暂无配置内容"}
      </pre>
    </Modal>
  );
}
