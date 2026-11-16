/** 容量统计弹窗：展示选中项的字节数 / 文件数与目录数统计 */
import { useEffect, useState } from "react";
import { Descriptions, Empty, Modal, message } from "antd";
import { getFileUsage } from "@/api/file";
import { formatBytes } from "@/utils/format";
import { reportError } from "@/utils/error";
import type { FileUsage } from "@/types/file";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  path: string; /** 要统计容量的路径（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function UsageModal({ open, path, onClose }: Props) {
  const [usage, setUsage] = useState<FileUsage | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!open || !path) return;
    setLoading(true);
    setUsage(null);
    getFileUsage(path)
      .then((data) => setUsage(data ?? null))
      .catch((e) => message.error(reportError(e, "统计容量失败")))
      .finally(() => setLoading(false));
  }, [open, path]);

  return (
    <Modal
      title="容量统计"
      open={open}
      onCancel={onClose}
      footer={null}
      destroyOnHidden
      width={520}
    >
      {loading && !usage ? (
        <Empty description="统计中..." />
      ) : (
        <Descriptions
          column={1}
          size="small"
          items={[
            { key: "path", label: "路径", children: usage?.path || "/" },
            { key: "abs", label: "绝对路径", children: usage?.abs_path ?? "-" },
            {
              key: "bytes",
              label: "占用空间",
              children: usage ? formatBytes(usage.bytes) : "-",
            },
            {
              key: "files",
              label: "文件数",
              children: usage?.file_count ?? "-",
            },
            { key: "dirs", label: "目录数", children: usage?.dir_count ?? "-" },
            {
              key: "elapsed",
              label: "耗时",
              children: usage ? `${usage.elapsed} ms` : "-",
            },
          ]}
        />
      )}
    </Modal>
  );
}
