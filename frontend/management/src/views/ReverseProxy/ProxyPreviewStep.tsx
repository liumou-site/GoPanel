/** 配置预览步骤（自 ProxyForm.tsx 拆分）：锁定部署目标引擎渲染、加载、下载 */
import { useEffect, useState } from "react";
import { Button, Space, Tag, Typography, message } from "antd";
import { DownloadOutlined } from "@ant-design/icons";
import { previewProxyConfig } from "@/api/proxy";
import type { ProxyFormData } from "@/types/manager/network/request";
import { reportError } from "@/utils/error";
import { parseDeployTarget, serverMeta } from "./ServerMeta";

interface Props {
  formValuesRef: React.MutableRefObject<ProxyFormData | null>; /** 表单值 ref（必填） */
  defaultType: string; /** 默认服务类型（无部署目标时的回退，必填） */
}

/** 预览引擎：以表单所选部署目标为准（nginx/openresty 共用 nginx 格式） */
function previewKind(targetKey: string, defaultType: string): string {
  const kind = parseDeployTarget(targetKey).kind;
  if (kind === "caddy") return "caddy";
  if (kind) return "nginx";
  return defaultType === "caddy" ? "caddy" : "nginx";
}

export default function ProxyPreviewStep({
  formValuesRef,
  defaultType,
}: Props) {
  const values = formValuesRef.current;
  const kind = previewKind(values?.deploy_target || "", defaultType);
  const meta = serverMeta[kind] || { label: kind, color: "default" };
  const [preview, setPreview] = useState<{
    content: string;
    filename: string;
  } | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);

  const loadPreview = async () => {
    const vals = formValuesRef.current;
    if (!vals) return;
    setPreviewLoading(true);
    try {
      const res = await previewProxyConfig(
        { ...vals },
        previewKind(vals.deploy_target || "", defaultType),
        vals.deploy_target,
      );
      setPreview({ content: res.content || "", filename: res.filename || "" });
    } catch (err) {
      message.error(reportError(err, "生成配置预览失败"));
    } finally {
      setPreviewLoading(false);
    }
  };

  // 进入预览步骤立刻按真实目标渲染一次
  useEffect(() => {
    void loadPreview();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 仅挂载时按部署目标加载一次
  }, []);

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
        <Space size={8}>
          <Tag color={meta.color}>{meta.label}</Tag>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            按部署目标渲染，与实际写盘一致
          </Typography.Text>
        </Space>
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
