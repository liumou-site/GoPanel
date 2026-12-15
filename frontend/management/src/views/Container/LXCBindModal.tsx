/** 目录绑定编辑弹窗：列表 / 新增 / 切换 / 移除 / 应用组，均先预览再确认。 */
import { useEffect, useState } from "react";
import { Alert, Button, Checkbox, Input, Modal, Space } from "antd";
import { PlusOutlined, SaveOutlined } from "@ant-design/icons";
import type { DockerContainerItem } from "@/types/container/response";
import { LXCBindGroupCreateModal } from "./LXCBindGroupCreateModal";
import { LXCBindGroupManageModal } from "./LXCBindGroupManageModal";
import { LXCBindGroupPicker } from "./LXCBindGroupPicker";
import { LXCBindPreviewModal } from "./LXCBindPreviewModal";
import { LXCBindTable } from "./LXCBindTable";
import { useLXCBindActions } from "./useLXCBindActions";

export function LXCBindModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const [source, setSource] = useState("");
  const [targetPath, setTargetPath] = useState("");
  const [readonly, setReadonly] = useState(false);
  const [manageOpen, setManageOpen] = useState(false);
  const [createGroupOpen, setCreateGroupOpen] = useState(false);
  const [groupsReload, setGroupsReload] = useState(0);

  const resetForm = () => {
    setSource("");
    setTargetPath("");
    setReadonly(false);
  };

  useEffect(() => {
    resetForm();
    setCreateGroupOpen(false);
  }, [target]);

  const actions = useLXCBindActions({
    target,
    onDone,
    onApplied: resetForm,
  });
  const busy = actions.submitting || actions.previewing;

  return (
    <>
      <Modal
        title={`目录绑定${target ? ` · ${target.name}` : ""}`}
        open={!!target}
        width={860}
        footer={null}
        onCancel={actions.submitting ? () => undefined : onClose}
        destroyOnHidden
      >
        <Space direction="vertical" size={12} style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="面板只写入 lxc.mount.entry，不会创建或删除宿主机目录"
            description="点击添加、切换、移除或应用绑定组会先预览变更；确认后才写入配置，运行中的容器会按需重启生效。"
          />
          <Space wrap size={8} align="start">
            <LXCBindGroupPicker
              actionLabel="应用绑定组"
              loading={busy}
              refreshKey={groupsReload}
              onAction={(group) => void actions.requestGroupPreview(group)}
              onManage={() => setManageOpen(true)}
            />
            <Button
              size="small"
              icon={<SaveOutlined />}
              disabled={busy || actions.rows.length === 0}
              onClick={() => setCreateGroupOpen(true)}
            >
              生成绑定组
            </Button>
          </Space>
          <Space.Compact style={{ width: "100%" }}>
            <Input
              style={{ width: "36%" }}
              placeholder="宿主机目录绝对路径，如 /vdb/data"
              value={source}
              onChange={(e) => setSource(e.target.value)}
            />
            <Input
              style={{ width: "30%" }}
              placeholder="容器内路径，如 /data"
              value={targetPath}
              onChange={(e) => setTargetPath(e.target.value)}
            />
            <Checkbox
              checked={readonly}
              onChange={(e) => setReadonly(e.target.checked)}
              style={{ margin: "0 12px", alignSelf: "center" }}
            >
              只读
            </Checkbox>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              loading={busy}
              onClick={() =>
                void actions.requestAddPreview(source, targetPath, readonly)
              }
            >
              添加
            </Button>
          </Space.Compact>
          <LXCBindTable
            rows={actions.rows}
            loading={actions.loading}
            submitting={busy}
            onToggle={(row) => void actions.requestTogglePreview(row)}
            onRemove={(row) => void actions.requestRemovePreview(row)}
          />
        </Space>
      </Modal>
      <LXCBindPreviewModal
        pending={actions.pending}
        confirming={actions.submitting}
        onCancel={actions.closePreview}
        onConfirm={() => void actions.confirmApply()}
      />
      <LXCBindGroupManageModal
        open={manageOpen}
        onClose={() => setManageOpen(false)}
        onChanged={() => setGroupsReload((value) => value + 1)}
      />
      {createGroupOpen && target ? (
        <LXCBindGroupCreateModal
          open
          containerName={target.name}
          binds={actions.rows}
          onClose={() => setCreateGroupOpen(false)}
          onCreated={() => setGroupsReload((value) => value + 1)}
        />
      ) : null}
    </>
  );
}
