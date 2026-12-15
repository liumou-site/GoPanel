/** 从容器当前目录绑定生成可复用绑定组。 */
import { useState } from "react";
import { Alert, Modal, Space, message } from "antd";
import { saveLXCBindGroup } from "@/api/lxc_bind_group";
import type { LXCBindGroup } from "@/types/container/lxc_bind_group";
import type { LXCBindMount } from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";
import { LXCBindGroupForm, type LXCBindGroupDraft } from "./LXCBindGroupForm";
import { validateLXCBindGroupDraft } from "./lxc_bind_group_validate";

/** 用容器名生成一个合法且可读的默认组名（最长 64 字符）。 */
function defaultGroupName(containerName: string): string {
  const base =
    containerName
      .trim()
      .replace(/[^a-zA-Z0-9_.-]/g, "-")
      .replace(/^[-.]+|[-.]+$/g, "") || "lxc";
  const suffix = "-binds";
  return `${base.slice(0, 64 - suffix.length)}${suffix}`;
}

export function LXCBindGroupCreateModal({
  open,
  containerName,
  binds,
  onClose,
  onCreated,
}: {
  open: boolean;
  containerName: string;
  binds: LXCBindMount[];
  onClose: () => void;
  onCreated?: (group: LXCBindGroup) => void;
}) {
  const [draft, setDraft] = useState<LXCBindGroupDraft>(() => ({
    name: defaultGroupName(containerName),
    description: `由容器 ${containerName} 的目录绑定生成`,
    binds: binds.map((row) => ({ ...row })),
  }));
  const [saving, setSaving] = useState(false);

  const save = async () => {
    const error = validateLXCBindGroupDraft(draft);
    if (error) {
      message.warning(error);
      return;
    }
    setSaving(true);
    try {
      const group = await saveLXCBindGroup({
        name: draft.name.trim(),
        description: draft.description.trim() || undefined,
        binds: draft.binds.map((row) => ({
          source: row.source.trim(),
          target: row.target.trim(),
          readonly: Boolean(row.readonly),
        })),
      });
      message.success(`绑定组 ${group.name} 已创建`);
      onCreated?.(group);
      onClose();
    } catch (err) {
      message.error(reportError(err, "生成绑定组失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title="生成绑定组"
      open={open}
      width={760}
      okText="保存绑定组"
      cancelText="取消"
      confirmLoading={saving}
      closable={!saving}
      maskClosable={!saving}
      onCancel={() => {
        if (!saving) onClose();
      }}
      onOk={() => void save()}
      destroyOnHidden
    >
      <Space direction="vertical" size={12} style={{ width: "100%" }}>
        <Alert
          type="info"
          showIcon
          message={`将容器 ${containerName} 当前的 ${binds.length} 条目录绑定保存为模板`}
          description="保存后可在创建容器或其他容器的目录绑定中复用；不会修改当前容器的挂载配置。"
        />
        <LXCBindGroupForm
          draft={draft}
          saving={saving}
          onChange={(next) => setDraft(next)}
        />
      </Space>
    </Modal>
  );
}
