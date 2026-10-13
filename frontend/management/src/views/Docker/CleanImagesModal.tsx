/** Docker 镜像清理弹窗：未标签镜像 / 未使用镜像两种模式批量清理
 *
 * 清理转为后台任务：确认后立即返回 task_id 并交给上层弹出进度弹窗，
 * 请求不设超时，可随时在「任务中心」查看实时进度与释放空间汇总。
 */
import { useEffect, useState } from "react";
import { Alert, Modal, Radio, Space, Table, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  cleanDockerImages,
  getDockerImageCleanCandidates,
} from "@/api/docker_clean";
import type { DockerImageCleanItem } from "@/types/docker/response";
import { reportError } from "@/utils/error";
import "./docker.css";

type CleanMode = "untagged" | "unused";

const MODE_OPTIONS: {
  value: CleanMode; /** 清理模式标识 */
  label: string; /** 模式显示名称 */
  desc: string; /** 模式说明描述 */
}[] = [
  {
    value: "untagged",
    label: "未标签镜像",
    desc: "清理标签为 none 且未被任何容器使用的镜像",
  },
  {
    value: "unused",
    label: "未使用镜像",
    desc: "清理未被任何容器使用的镜像",
  },
];

/** 镜像 ID 展示为短 ID（sha256 前 12 位） */
function shortID(id: string): string {
  return id.length > 12 ? id.slice(7, 19) : id;
}

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消/关闭回调（必填） */
  onTaskCreated: (
    taskId: string,
    title: string,
  ) => void; /** 清理任务创建回调（必填） */
}

export default function CleanImagesModal({
  open,
  onCancel,
  onTaskCreated,
}: Props) {
  const [mode, setMode] = useState<CleanMode>("untagged");
  const [rows, setRows] = useState<DockerImageCleanItem[]>([]);
  const [selected, setSelected] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [cleaning, setCleaning] = useState(false);

  const load = async (m: CleanMode) => {
    setLoading(true);
    try {
      const list = await getDockerImageCleanCandidates(m);
      setRows(list);
      setSelected(list.map((r) => r.id));
    } catch (err) {
      message.error(reportError(err, "查询可清理镜像失败"));
    } finally {
      setLoading(false);
    }
  };

  // 打开时加载当前模式候选；默认全选
  useEffect(() => {
    if (open) {
      setRows([]);
      setSelected([]);
      load(mode);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const switchMode = (m: CleanMode) => {
    setMode(m);
    load(m);
  };

  const submit = async () => {
    if (selected.length === 0) {
      message.warning("请选择要清理的镜像");
      return;
    }
    setCleaning(true);
    try {
      const { task_id } = await cleanDockerImages(selected, mode);
      message.info("已创建清理任务：在后台执行，可查看实时进度");
      onTaskCreated(task_id, `清理镜像 [${selected.length} 个]`);
      onCancel();
    } catch (err) {
      message.error(reportError(err, "创建镜像清理任务失败"));
    } finally {
      setCleaning(false);
    }
  };

  const columns: ColumnsType<DockerImageCleanItem> = [
    {
      title: "ID",
      dataIndex: "id",
      key: "id",
      render: (v: string) => <code>{shortID(v)}</code>,
    },
    {
      title: "标签",
      dataIndex: "tags",
      key: "tags",
      render: (v?: string[]) => (v && v.length > 0 ? v.join(", ") : "-"),
      ellipsis: true,
    },
    {
      title: "大小",
      dataIndex: "size_bytes",
      key: "size_bytes",
      width: 100,
      render: (v: number) => `${(v / 1024 / 1024).toFixed(1)} MB`,
    },
  ];

  const current = MODE_OPTIONS.find((o) => o.value === mode);

  return (
    <Modal
      title="清理镜像"
      open={open}
      onCancel={() => {
        if (!cleaning) {
          onCancel();
        }
      }}
      onOk={submit}
      okText="确认清理"
      cancelText="取消"
      okButtonProps={{
        danger: true,
        disabled: selected.length === 0,
        loading: cleaning,
      }}
      width={680}
      maskClosable={!cleaning}
    >
      <Space direction="vertical" style={{ width: "100%" }} size={12}>
        <Radio.Group
          value={mode}
          onChange={(e) => switchMode(e.target.value as CleanMode)}
          optionType="button"
          buttonStyle="solid"
        >
          {MODE_OPTIONS.map((o) => (
            <Radio.Button key={o.value} value={o.value}>
              {o.label}
            </Radio.Button>
          ))}
        </Radio.Group>
        <Alert
          type="info"
          showIcon
          message={current?.desc}
          description={
            loading
              ? "正在查询可清理镜像…"
              : `共发现 ${rows.length} 个候选镜像，默认全部勾选，可手动取消`
          }
        />
        <Table
          rowKey="id"
          size="small"
          loading={loading}
          columns={columns}
          dataSource={rows}
          rowSelection={{
            selectedRowKeys: selected,
            onChange: (keys) => setSelected(keys as string[]),
          }}
          pagination={{ pageSize: 8, showTotal: (t) => `共 ${t} 条` }}
          scroll={{ y: 320 }}
        />
      </Space>
    </Modal>
  );
}
