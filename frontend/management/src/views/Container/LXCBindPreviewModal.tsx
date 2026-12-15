/** 目录绑定预览弹窗：展示后端只读变更计划，确认后才执行写操作。 */
import { Alert, Descriptions, Modal, Tag, Typography } from "antd";
import type {
  LXCBindGroup,
  LXCBindGroupApplyPreviewResult,
} from "@/types/container/lxc_bind_group";
import type { LXCBindPreviewResult } from "@/types/container/lxc_image";
import { DetailTable } from "./detailShared";

/** 待确认的预览：单条调整或绑定组应用。 */
export type LXCBindPending =
  | {
      kind: "single";
      preview: LXCBindPreviewResult;
      apply: {
        action: "add" | "remove";
        source: string;
        target?: string;
        readonly?: boolean;
      };
    }
  | {
      kind: "group";
      preview: LXCBindGroupApplyPreviewResult;
      group: LXCBindGroup;
    };

interface PreviewRow {
  key: string;
  action: string;
  source: string;
  target: string;
  mode: string;
}

const ACTION_COLORS: Record<string, string> = {
  新增: "green",
  更新: "blue",
  跳过: "default",
  移除: "orange",
  移除旧行: "orange",
};

const modeText = (readonly?: boolean) => (readonly ? "只读" : "读写");

function buildGroupRows(pending: Extract<LXCBindPending, { kind: "group" }>) {
  const { preview } = pending;
  const rows: PreviewRow[] = [];
  for (const bind of preview.added) {
    rows.push({
      key: `add-${bind.source}`,
      action: "新增",
      source: bind.source,
      target: bind.target,
      mode: modeText(bind.readonly),
    });
  }
  for (const bind of preview.updated) {
    rows.push({
      key: `update-${bind.source}`,
      action: "更新",
      source: bind.source,
      target: bind.target,
      mode: modeText(bind.readonly),
    });
  }
  for (const bind of preview.skipped) {
    rows.push({
      key: `skip-${bind.source}`,
      action: "跳过",
      source: bind.source,
      target: bind.target,
      mode: modeText(bind.readonly),
    });
  }
  for (const source of preview.remove_sources) {
    rows.push({
      key: `remove-${source}`,
      action: "移除旧行",
      source,
      target: "-",
      mode: "-",
    });
  }
  return rows;
}

const COLUMNS = [
  {
    title: "操作",
    dataIndex: "action",
    width: 100,
    render: (value: string) => (
      <Tag color={ACTION_COLORS[value] ?? "default"}>{value}</Tag>
    ),
  },
  { title: "宿主机目录", dataIndex: "source", ellipsis: true },
  { title: "容器内路径", dataIndex: "target" },
  { title: "模式", dataIndex: "mode", width: 80 },
];

export function LXCBindPreviewModal({
  pending,
  confirming,
  onCancel,
  onConfirm,
}: {
  pending: LXCBindPending | null;
  confirming: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const wouldChange = pending ? pending.preview.would_change : false;
  return (
    <Modal
      title="确认目录绑定调整"
      open={!!pending}
      width={720}
      onCancel={onCancel}
      okText="确认应用"
      cancelText="取消"
      okButtonProps={{ loading: confirming, disabled: !wouldChange }}
      cancelButtonProps={{ disabled: confirming }}
      onOk={onConfirm}
      destroyOnHidden
    >
      {pending ? (
        <>
          <Typography.Paragraph type="secondary">
            预览由后端按当前配置只读计算；确认时以实际配置为准。
          </Typography.Paragraph>
          {pending.preview.would_restart ? (
            <Alert
              type="warning"
              showIcon
              message="确认后将停止并启动容器"
              description="容器会短暂中断，请确认已保存正在运行的工作。"
              style={{ marginBottom: 12 }}
            />
          ) : null}
          {pending.kind === "single" ? (
            <Descriptions size="small" bordered column={1}>
              <Descriptions.Item label="操作">
                {pending.preview.action === "add"
                  ? "新增绑定"
                  : pending.preview.action === "update"
                    ? "切换读写模式"
                    : "移除绑定"}
              </Descriptions.Item>
              <Descriptions.Item label="宿主机目录">
                {pending.apply.source}
              </Descriptions.Item>
              <Descriptions.Item label="容器内路径">
                {pending.apply.target || "-"}
              </Descriptions.Item>
              <Descriptions.Item label="当前模式">
                {pending.preview.current
                  ? modeText(pending.preview.current.readonly)
                  : "-"}
              </Descriptions.Item>
              <Descriptions.Item label="调整后">
                {pending.apply.action === "remove"
                  ? "移除绑定"
                  : modeText(pending.preview.desired?.readonly)}
              </Descriptions.Item>
            </Descriptions>
          ) : (
            <DetailTable
              title="绑定组变更"
              rows={buildGroupRows(pending)}
              columns={COLUMNS}
              rowKey={(row) => row.key}
              empty="绑定组无变更"
            />
          )}
        </>
      ) : null}
    </Modal>
  );
}
