/**
 * 文件内容弹窗：只读预览 + 文本在线编辑
 *
 * - 二进制 / 超大文件由后端判定（is_text / truncated），此处只呈现结果；
 * - 保存成功后回调 onSaved 让页面刷新目录（大小与修改时间会变）。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Empty, Input, Modal, Space, Tag, message } from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import { readFileContent, saveFileContent } from "@/api/file";
import { formatBytes, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";
import CopyButton from "@/components/CopyButton";
import type { FileEntry } from "@/types/file";

interface Props {
  entry: FileEntry | null; /** 正在查看的文件条目（必填，null 表示关闭） */
  open: boolean; /** 弹窗是否打开（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
  onSaved: () => void; /** 内容保存成功回调（必填） */
}

export default function FileContentModal({
  entry,
  open,
  onClose,
  onSaved,
}: Props) {
  const [content, setContent] = useState("");
  const [meta, setMeta] = useState<{ size: number; mod_time: string } | null>(
    null,
  );
  const [truncated, setTruncated] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    if (!entry) return;
    setLoading(true);
    try {
      const view = await readFileContent(entry.path);
      setContent(view?.content ?? "");
      setTruncated(view?.truncated ?? false);
      setMeta({ size: view?.size ?? 0, mod_time: view?.mod_time ?? "" });
    } catch (e) {
      message.error(reportError(e, "读取文件失败"));
      onClose();
    } finally {
      setLoading(false);
    }
  }, [entry, onClose]);

  useEffect(() => {
    if (open && entry) {
      setContent("");
      setMeta(null);
      setTruncated(false);
      load();
    }
  }, [open, entry, load]);

  const save = async () => {
    if (!entry) return;
    setSaving(true);
    try {
      await saveFileContent(entry.path, content);
      message.success("已保存");
      onSaved();
      onClose();
    } catch (e) {
      message.error(reportError(e, "保存文件失败"));
    } finally {
      setSaving(false);
    }
  };

  const editable = !entry?.is_readonly && entry?.is_text && !truncated;

  return (
    <Modal
      title={entry?.path}
      open={open}
      onCancel={onClose}
      width={860}
      footer={
        <Space>
          <CopyButton
            label="文件内容"
            getText={() => content}
            disabled={!content || loading}
          />
          <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
            重新加载
          </Button>
          <Button
            type="primary"
            icon={<SaveOutlined />}
            disabled={!editable}
            loading={saving}
            onClick={save}
          >
            保存
          </Button>
        </Space>
      }
    >
      {meta && (
        <Space style={{ marginBottom: 8 }} wrap>
          <Tag>{formatBytes(meta.size)}</Tag>
          <Tag>{formatDateTime(meta.mod_time)}</Tag>
          {entry?.is_readonly && <Tag color="orange">只读</Tag>}
          {truncated && <Tag color="red">内容已截断，无法保存</Tag>}
        </Space>
      )}
      {truncated && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 8 }}
          message="文件过大，仅展示开头部分；为避免写坏文件，已禁用保存"
        />
      )}
      {!entry?.is_text && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 8 }}
          message="该文件被判定为二进制文件，仅提供下载，不支持在线编辑（UTF-8 / GBK / UTF-16 文本可正常编辑）"
        />
      )}
      {loading && !meta ? (
        <Empty description="加载中..." />
      ) : (
        <Input.TextArea
          className="fm-editor-textarea"
          value={content}
          readOnly={!editable}
          onChange={(e) => setContent(e.target.value)}
          autoSize={{ minRows: 16, maxRows: 26 }}
        />
      )}
    </Modal>
  );
}
