/** 复制 / 移动弹窗：目标目录输入 + 是否覆盖 */
import { useEffect, useState } from "react";
import { Checkbox, Form, Modal, TreeSelect } from "antd";
import type { FileEntry } from "@/types/file";
import type { TreeSelectNode } from "../tree";

interface Props {
  open: boolean;
  /** 操作类型：复制 / 移动（仅影响文案） */
  action: "copy" | "move";
  entries: FileEntry[]; /** 待操作的文件条目列表（必填） */
  currentPath: string; /** 当前目录路径（必填） */
  /** 目录树选项（用户手输目录名时给出候选） */
  options: TreeSelectNode[];
  loading?: boolean; /** 提交中状态（可选） */
  onSubmit: (
    target: string,
    overwrite: boolean,
  ) => void; /** 提交复制/移动回调（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function TransferModal({
  open,
  action,
  entries,
  currentPath,
  options,
  loading,
  onSubmit,
  onClose,
}: Props) {
  const [target, setTarget] = useState("");
  const [overwrite, setOverwrite] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setTarget(currentPath);
    setOverwrite(false);
    setError(null);
  }, [open, currentPath]);

  const submit = () => {
    const value = target.trim();
    if (value.startsWith("/")) {
      setError("请填写相对文件管理根目录的路径（不要以 / 开头）");
      return;
    }
    onSubmit(value, overwrite);
  };

  const label = action === "copy" ? "复制" : "移动";

  return (
    <Modal
      title={label}
      open={open}
      onCancel={onClose}
      onOk={submit}
      confirmLoading={loading}
      destroyOnHidden
      width={560}
    >
      <Form layout="vertical">
        <Form.Item label="待操作项">
          {entries.map((e) => (
            <div key={e.path} className="fm-toolbar-path">
              {e.path}
            </div>
          ))}
        </Form.Item>
        <Form.Item
          label="目标目录（相对根目录）"
          validateStatus={error ? "error" : undefined}
          help={error ?? "留空表示根目录；目标必须是已存在的目录"}
        >
          <TreeSelect
            value={target}
            treeData={options}
            treeDefaultExpandAll
            allowClear
            showSearch
            placeholder="选择或输入目标目录"
            treeNodeFilterProp="title"
            onChange={(value) => {
              setTarget(value ?? "");
              setError(null);
            }}
            styles={{ popup: { root: { maxHeight: 320, overflow: "auto" } } }}
          />
        </Form.Item>
        <Form.Item>
          <Checkbox
            checked={overwrite}
            onChange={(e) => setOverwrite(e.target.checked)}
          >
            目标存在同名项时覆盖
          </Checkbox>
        </Form.Item>
      </Form>
    </Modal>
  );
}
