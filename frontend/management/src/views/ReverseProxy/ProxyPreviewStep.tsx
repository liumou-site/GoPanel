/** 配置预览步骤（自 ProxyForm.tsx 拆分）：NGINX/Caddy 切换、加载、下载 */
import { useEffect, useState } from "react";
import { Button, message, Segmented } from "antd";
import { DownloadOutlined } from "@ant-design/icons";
import { previewProxyConfig } from "@/api/proxy";
import type { ProxyFormData } from "@/types/manager/network/request";
import type { WebServerTarget } from "@/types/manager/network/proxy";
import { reportError } from "@/utils/error";

interface Props {
  formValuesRef: React.MutableRefObject<ProxyFormData | null>; /** 表单值 ref（必填） */
  defaultType: string; /** 默认服务类型（必填） */
  targets: WebServerTarget[]; /** 已安装的部署目标（用于对齐实际渲染引擎） */
}

/** nginx / openresty 共用 nginx 格式，其余按 caddy 处理 */
function kindOfTarget(target?: WebServerTarget): string {
  if (!target) return "";
  return target.kind === "caddy" ? "caddy" : "nginx";
}

export default function ProxyPreviewStep({
  formValuesRef,
  defaultType,
  targets,
}: Props) {
  const deployTarget = targets.find(
    (t) => t.key === formValuesRef.current?.deploy_target,
  );
  const targetKind = kindOfTarget(deployTarget);
  const [previewType, setPreviewType] = useState(
    targetKind || (defaultType === "caddy" ? "caddy" : "nginx"),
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
        { ...values },
        type,
        values.deploy_target,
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

  // 进入预览步骤立刻渲染一次：只在切换 Tab 时加载会让默认 Tab 恒显示
  // 「暂无配置内容」，用户必须先点一次分段控件才看得到配置。
  useEffect(() => {
    void loadPreview(previewType);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 仅挂载时按默认类型加载一次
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
      {targetKind && targetKind !== previewType && (
        <div style={{ marginBottom: 12, color: "#d46b08" }}>
          当前仅按格式预览，实际部署以所选目标为准
        </div>
      )}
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
