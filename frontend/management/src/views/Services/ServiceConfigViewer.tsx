/**
 * 配置文件内容查看弹窗
 *
 * 按需调用 GET /manager/services/:name/config?path= 拉取内容：
 * 容器服务自动经挂载映射读取宿主机文件，失败时由后端经 Docker API 兜底。
 */

import { useEffect, useState } from "react";
import { Alert, Modal, Spin } from "antd";
import { getServiceConfig } from "@/api/services";
import type { ServiceFileContent } from "@/types/services/response";
import { reportError } from "@/utils/error";

interface ServiceConfigViewerProps {
  /** 弹窗是否打开（必填） */
  open: boolean;
  /** 服务标识（必填） */
  serviceName: string;
  /** 当前选中的容器 ID（多实例场景，透传给后端按选中容器读取） */
  container?: string;
  /** 配置文件逻辑路径（必填） */
  path: string;
  /** 弹窗标题（必填） */
  title: string;
  /** 关闭回调（必填） */
  onClose: () => void;
}

export default function ServiceConfigViewer({
  open,
  serviceName,
  container,
  path,
  title,
  onClose,
}: ServiceConfigViewerProps) {
  const [loading, setLoading] = useState(false);
  const [data, setData] = useState<ServiceFileContent | null>(null);

  useEffect(() => {
    if (!open || !path) return;
    setLoading(true);
    setData(null);
    getServiceConfig(serviceName, path, container)
      .then(setData)
      .catch((e: unknown) => {
        reportError(e, "读取配置文件");
      })
      .finally(() => setLoading(false));
  }, [open, serviceName, container, path]);

  return (
    <Modal
      open={open}
      title={title}
      onCancel={onClose}
      footer={null}
      width={860}
      destroyOnHidden
    >
      <Spin spinning={loading}>
        {data?.truncated && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 12 }}
            message="文件内容较长，仅展示前 64KB"
          />
        )}
        {data && (
          <div
            style={{
              color: "var(--motrix-text-muted)",
              marginBottom: 12,
              fontSize: 12,
            }}
          >
            读取方式：{data.read_via}
            {data.host_path ? ` · 宿主机路径：${data.host_path}` : ""}
          </div>
        )}
        <pre
          style={{
            maxHeight: "60vh",
            overflow: "auto",
            background: "var(--motrix-bg)",
            padding: 12,
            borderRadius: 6,
            fontSize: 12,
            lineHeight: 1.6,
          }}
        >
          {data?.content ?? ""}
        </pre>
      </Spin>
    </Modal>
  );
}
