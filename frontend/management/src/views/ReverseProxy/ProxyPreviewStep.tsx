/** 配置预览步骤（自 ProxyForm.tsx 拆分）：NGINX/Caddy 切换、加载、下载 */
import { useState } from "react";
import { Button, message, Segmented } from "antd";
import { DownloadOutlined } from "@ant-design/icons";
import { previewProxyConfig } from "@/api/proxy";
import type {
  ProxyBindItem,
  ProxyFormData,
} from "@/types/manager/network/request";
import { reportError } from "@/utils/error";

interface Props {
  formValuesRef: React.MutableRefObject<ProxyFormData | null>; /** 表单值 ref（必填） */
  bindsRef: React.MutableRefObject<ProxyBindItem[]>; /** 上游绑定 ref（必填） */
  defaultType: string; /** 默认服务类型（必填） */
}

export default function ProxyPreviewStep({
  formValuesRef,
  bindsRef,
  defaultType,
}: Props) {
  const [previewType, setPreviewType] = useState(
    defaultType === "caddy" ? "caddy" : "nginx",
  );
  const [preview, setPreview] = useState<{
    content: string;
    filename: string;
  } | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);

  const loadPreview = async (type: string) => {
    const values = formValuesRef.current;
    if (!values) return;
    setPreviewLoading(true);
    try {
      const res = await previewProxyConfig(
        { ...values, upstreams: bindsRef.current },
        type,
      );
      setPreview({ content: res.content || "", filename: res.filename || "" });
    } catch (err) {
      message.error(reportError(err, "生成配置预览失败"));
    } finally {
      setPreviewLoading(false);
    }
  };

  const handleTypeChange = (value: string | number) => {
    const kind = String(value);
    setPreviewType(kind);
    loadPreview(kind);
  };

  const handleDownload = () => {
    if (!preview?.content) return;
    const blob = new Blob([preview.content], {
      type: "text/plain;charset=utf-8",
    });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = preview.filename || "site.conf";
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <div>
      <div
        style={{
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
          marginBottom: 12,
        }}
      >
        <Segmented
          value={previewType}
          onChange={handleTypeChange}
          options={[
            { label: "NGINX", value: "nginx" },
            { label: "OpenResty", value: "openresty" },
            { label: "Caddy", value: "caddy" },
          ]}
        />
        <Button
          icon={<DownloadOutlined />}
          onClick={handleDownload}
          disabled={!preview?.content}
        >
          下载配置
        </Button>
      </div>
      <pre
        style={{
          margin: 0,
          padding: 12,
          maxHeight: 420,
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
        {previewLoading ? "加载中…" : preview?.content || "暂无配置内容"}
      </pre>
    </div>
  );
}
