/** 压缩弹窗：归档文件名 + 格式（zip / tar / tar.gz / tar.bz2 / tar.xz） */
import { useEffect, useState } from "react";
import { Form, Input, Modal, Radio, Space } from "antd";
import type { FileEntry } from "@/types/file";

/** 与后端 model/file 的 ArchiveFormats 保持一致 */
const FORMATS = [
  { value: "zip", label: "zip" },
  { value: "tar", label: "tar" },
  { value: "tar.gz", label: "tar.gz" },
  { value: "tar.bz2", label: "tar.bz2（仅解压）" },
  { value: "tar.xz", label: "tar.xz（仅解压）" },
];

/** 可由服务端新建的格式（bz2 / xz 标准库不支持写出，后端会明确报错） */
const WRITABLE = new Set(["zip", "tar", "tar.gz"]);

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  entries: FileEntry[]; /** 待压缩的文件条目列表（必填） */
  loading?: boolean; /** 提交中状态（可选） */
  onSubmit: (name: string, format: string) => void; /** 提交压缩回调（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function CompressModal({
  open,
  entries,
  loading,
  onSubmit,
  onClose,
}: Props) {
  const [name, setName] = useState("");
  const [format, setFormat] = useState("zip");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setName(entries.length === 1 ? entries[0].name : "archive");
    setFormat("zip");
    setError(null);
  }, [open, entries]);

  const submit = () => {
    const trimmed = name.trim();
    if (!trimmed) {
      setError("归档名不能为空");
      return;
    }
    if (!WRITABLE.has(format)) {
      setError(`暂不支持新建 ${format} 格式，请选择 zip / tar / tar.gz`);
      return;
    }
    onSubmit(trimmed, format);
  };

  return (
    <Modal
      title="压缩"
      open={open}
      onCancel={onClose}
      onOk={submit}
      confirmLoading={loading}
      destroyOnHidden
      width={520}
    >
      <Form layout="vertical">
        <Form.Item label="待压缩项">
          <Space wrap>
            {entries.map((e) => (
              <span key={e.path} className="fm-toolbar-path">
                {e.name}
              </span>
            ))}
          </Space>
        </Form.Item>
        <Form.Item
          label="归档名"
          validateStatus={
            error && error.includes("归档名") ? "error" : undefined
          }
          help={error && error.includes("归档名") ? error : undefined}
          extra="扩展名会按所选格式自动补全"
        >
          <Input
            value={name}
            autoFocus
            onChange={(e) => {
              setName(e.target.value);
              setError(null);
            }}
          />
        </Form.Item>
        <Form.Item
          label="格式"
          validateStatus={error && error.includes("格式") ? "error" : undefined}
          help={error && error.includes("格式") ? error : undefined}
        >
          <Radio.Group
            value={format}
            onChange={(e) => {
              setFormat(e.target.value);
              setError(null);
            }}
          >
            <Space wrap>
              {FORMATS.map((f) => (
                <Radio key={f.value} value={f.value}>
                  {f.label}
                </Radio>
              ))}
            </Space>
          </Radio.Group>
        </Form.Item>
      </Form>
    </Modal>
  );
}
