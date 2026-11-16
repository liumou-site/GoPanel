/** 权限修改弹窗：八进制权限（常见值快捷选择 + 自定义） */
import { useEffect, useState } from "react";
import { Checkbox, Form, Input, Modal, Radio, Space } from "antd";
import type { FileEntry } from "@/types/file";

const PRESETS = ["755", "750", "700", "644", "640", "600", "777"];

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  entries: FileEntry[]; /** 待修改权限的文件条目列表（必填） */
  loading?: boolean; /** 提交中状态（可选） */
  onSubmit: (
    mode: string,
    recursive: boolean,
  ) => void; /** 提交权限修改回调（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function ChmodModal({
  open,
  entries,
  loading,
  onSubmit,
  onClose,
}: Props) {
  const [mode, setMode] = useState("755");
  const [custom, setCustom] = useState("");
  const [recursive, setRecursive] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setMode("755");
    setCustom("");
    setRecursive(false);
    setError(null);
  }, [open]);

  const hasDir = entries.some((e) => e.kind === "dir");

  const submit = () => {
    const value = custom.trim() || mode;
    if (!/^[0-7]{3,4}$/.test(value)) {
      setError("权限值应为 3-4 位八进制数字（如 755）");
      return;
    }
    onSubmit(value, recursive && hasDir);
  };

  return (
    <Modal
      title="修改权限"
      open={open}
      onCancel={onClose}
      onOk={submit}
      confirmLoading={loading}
      destroyOnHidden
      width={520}
    >
      <Form layout="vertical">
        <Form.Item label="目标">
          <Space wrap>
            {entries.map((e) => (
              <span key={e.path} className="fm-toolbar-path">
                {e.name}
                {e.kind === "dir" ? "/" : ""}
              </span>
            ))}
          </Space>
        </Form.Item>
        <Form.Item
          label="权限"
          validateStatus={error ? "error" : undefined}
          help={error}
        >
          <Radio.Group
            value={custom ? "" : mode}
            onChange={(e) => {
              setMode(e.target.value);
              setCustom("");
              setError(null);
            }}
          >
            <Space wrap>
              {PRESETS.map((p) => (
                <Radio key={p} value={p}>
                  {p}
                </Radio>
              ))}
            </Space>
          </Radio.Group>
          <Input
            style={{ marginTop: 8 }}
            value={custom}
            placeholder="自定义（八进制，如 644）"
            onChange={(e) => {
              setCustom(e.target.value);
              setError(null);
            }}
          />
        </Form.Item>
        {hasDir && (
          <Form.Item>
            <Checkbox
              checked={recursive}
              onChange={(e) => setRecursive(e.target.checked)}
            >
              递归应用到目录内所有条目
            </Checkbox>
          </Form.Item>
        )}
      </Form>
    </Modal>
  );
}
