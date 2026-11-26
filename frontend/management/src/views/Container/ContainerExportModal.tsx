/**
 * 容器 YAML 导出弹窗：先预览内容，再按需复制 / 下载
 *
 * 背景（ISSUE #214）：原先点「导出 YAML」直接触发浏览器下载，用户看不见内容、
 * 也无法只取其中几行。现在同一次导出请求的结果（Blob + 文件名 + 内容来源）
 * 由本弹窗承接：正文只读预览，底部提供「一键复制」与「下载文件」。
 *
 * - 下载复用预览已取的 Blob，不再二次请求后端，避免预览与下载内容不一致；
 * - 文件名优先用服务端 Content-Disposition 的建议名，缺失时按容器名兜底；
 * - 预览为只读，导出内容由后端生成，前端不做编辑（要改请去「编排」Tab 保存）。
 */
import { useEffect, useState } from "react";
import { Alert, Button, Modal, Space, Spin, Tag, message } from "antd";
import {
  CopyOutlined,
  DownloadOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import type { DockerExportResult } from "@/api/container";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import { copyToClipboard } from "@/utils/clipboard";

interface Props {
  /** 导出的容器名（必填，用于标题与兜底文件名） */
  name: string;
  /** 导出结果（必填，null 表示未加载完成） */
  detail: DockerExportResult | null;
  /** 内容文本（必填，空串表示内容为空） */
  content: string;
  loading: boolean; /** 是否正在请求导出内容（必填） */
  error: string; /** 请求失败原因（必填，空串表示无错误） */
  onReload: () => void; /** 重新拉取导出内容回调（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function ContainerExportModal({
  name,
  detail,
  content,
  loading,
  error,
  onReload,
  onClose,
}: Props) {
  const [copying, setCopying] = useState(false);
  const open = !!name;

  // 每次打开重置一次复制态，避免上一次的 loading 残留
  useEffect(() => {
    if (open) setCopying(false);
  }, [open, name]);

  const filename =
    detail?.filename ||
    (detail?.source === "compose"
      ? `${name}-compose-project.yml`
      : `${name}-compose.yml`);

  const copy = async () => {
    setCopying(true);
    try {
      const ok = await copyToClipboard(content);
      if (ok) {
        message.success("YAML 已复制到剪贴板");
      } else {
        message.error("复制失败，请手动选择文本复制");
      }
    } catch (e) {
      message.error(reportError(e, "复制 YAML 失败"));
    } finally {
      setCopying(false);
    }
  };

  const download = () => {
    if (!detail?.blob) return;
    downloadBlob(detail.blob, filename);
    message.success("已开始下载");
  };

  return (
    <Modal
      open={open}
      title={`导出 YAML — ${name}`}
      width={880}
      onCancel={onClose}
      // 关闭即卸载内容：下次打开不会闪上一个容器的 YAML（与仓库其他弹窗一致）
      destroyOnHidden
      footer={
        <Space>
          <Button
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={onReload}
          >
            重新获取
          </Button>
          <Button
            icon={<CopyOutlined />}
            disabled={!content}
            loading={copying}
            onClick={copy}
          >
            一键复制
          </Button>
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            disabled={!detail?.blob}
            onClick={download}
          >
            下载文件
          </Button>
        </Space>
      }
    >
      <Space style={{ marginBottom: 8 }} wrap>
        <Tag>{filename}</Tag>
        <Tag color={detail?.source === "compose" ? "blue" : "default"}>
          {detail?.source === "compose" ? "原始编排文件" : "逐容器反推"}
        </Tag>
        {loading && <Spin size="small" />}
        <span className="docker-export-size">{content.length} 字符</span>
      </Space>
      {error ? (
        <Alert type="error" showIcon title={error} />
      ) : (
        <pre className="docker-yaml-preview" data-loading={loading}>
          {loading && !content
            ? "正在获取导出内容..."
            : content || "导出内容为空"}
        </pre>
      )}
    </Modal>
  );
}
