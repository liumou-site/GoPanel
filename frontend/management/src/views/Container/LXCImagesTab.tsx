/** LXC 专属镜像页：镜像加速 + 本地镜像列表（默认视图）+ 拉取 / 上传 / 创建容器；在线镜像索引点击弹出。 */
import {
  Button,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import {
  CloudDownloadOutlined,
  CloudServerOutlined,
  CloudUploadOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { getLXCImages, getLXCMirror, removeLXCImage } from "@/api/lxc_image";
import type {
  LXCImageEntry,
  LXCMirrorSettings,
  LXCPullImageOptions,
} from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import { useListPagination } from "./listPagination";
import LXCMirrorCard from "./LXCMirrorCard";
import { LXCIndexPanel } from "./LXCIndexPanel";
import { LXCPullModal } from "./LXCImageModals";
import { LXCCreateModal } from "./LXCCreateModal";
import { LXCUploadModal } from "./LXCUploadModal";
import TaskProgressModal from "./TaskProgressModal";

const formatSize = (bytes: number) => {
  if (!bytes) return "-";
  if (bytes >= 1 << 30) return `${(bytes / (1 << 30)).toFixed(2)} GiB`;
  if (bytes >= 1 << 20) return `${(bytes / (1 << 20)).toFixed(1)} MiB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(0)} KiB`;
  return `${bytes} B`;
};

const formatTime = (seconds: number) =>
  seconds ? new Date(seconds * 1000).toLocaleString("zh-CN") : "-";

export default function LXCImagesTab({
  allowCreate = true,
}: {
  allowCreate?: boolean;
}) {
  const [rows, setRows] = useState<LXCImageEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [mirror, setMirror] = useState<LXCMirrorSettings | null>(null);
  const [pullOpen, setPullOpen] = useState(false);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [createImage, setCreateImage] = useState<LXCImageEntry | null>(null);
  const [pullInitial, setPullInitial] = useState<LXCPullImageOptions | null>(
    null,
  );
  // 在线镜像索引弹窗：默认只显示本地镜像列表，索引由用户主动点击弹出
  const [indexOpen, setIndexOpen] = useState(false);
  const { resetPage, pagination } = useListPagination("个 LXC 镜像");

  const load = useCallback(async (refresh = false) => {
    setLoading(true);
    try {
      const [items, mirrorSettings] = await Promise.all([
        getLXCImages(refresh),
        getLXCMirror(),
      ]);
      setRows(items);
      setMirror(mirrorSettings);
    } catch (err) {
      message.error(reportError(err, "加载 LXC 镜像失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  // 拉取镜像的后台任务：进度弹窗轮询过程输出，关闭后强制重扫列表
  const pullTask = useBackgroundTask(() => {
    void load(true);
  });

  useEffect(() => {
    void load();
  }, [load]);

  const remove = async (id: string) => {
    try {
      await removeLXCImage(id);
      message.success(`已删除 ${id}`);
      resetPage();
      await load(true);
    } catch (err) {
      message.error(reportError(err, "删除 LXC 镜像失败"));
    }
  };

  return (
    <>
      <LXCMirrorCard
        settings={mirror}
        onSaved={(next) => {
          setMirror(next);
          void load();
        }}
      />
      <Space style={{ marginBottom: 12 }} wrap>
        <Button
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={() => void load(true)}
        >
          刷新
        </Button>
        <Button
          type="primary"
          icon={<CloudDownloadOutlined />}
          onClick={() => setPullOpen(true)}
        >
          拉取镜像
        </Button>
        <Button
          icon={<CloudUploadOutlined />}
          onClick={() => setUploadOpen(true)}
        >
          上传本地镜像
        </Button>
        <Button
          icon={<CloudServerOutlined />}
          onClick={() => setIndexOpen(true)}
        >
          在线镜像索引
        </Button>
        <span className="text-secondary">
          远程镜像来自 LXC download 缓存；本地上传保存为 local/&lt;名称&gt;；
          PVE 模板缓存 / 自定义目录中的归档文件会直接列出
        </span>
      </Space>
      <Modal
        open={indexOpen}
        title="在线镜像索引"
        width={1080}
        footer={null}
        destroyOnHidden
        onCancel={() => setIndexOpen(false)}
      >
        <LXCIndexPanel
          mirror={mirror?.mirror || ""}
          onPull={(target) => {
            setIndexOpen(false);
            setPullInitial(target);
            setPullOpen(true);
          }}
        />
      </Modal>
      <Table<LXCImageEntry>
        rowKey="id"
        loading={loading}
        dataSource={rows}
        pagination={pagination(rows.length)}
        columns={[
          {
            title: "镜像",
            dataIndex: "id",
            render: (_, row) => (
              <Space direction="vertical" size={0}>
                <span>{row.name}</span>
                {row.source === "remote" ? (
                  <span className="text-secondary">
                    {row.dist} / {row.release} / {row.arch} / {row.variant}
                  </span>
                ) : (
                  <span className="text-secondary">{row.file || row.id}</span>
                )}
              </Space>
            ),
          },
          {
            title: "绝对路径",
            dataIndex: "path",
            width: 300,
            render: (path: string, row) =>
              path ? (
                <Typography.Text
                  copyable={{ text: path }}
                  style={{ fontSize: 12 }}
                >
                  {path}
                </Typography.Text>
              ) : (
                <span className="text-secondary">{row.file || "-"}</span>
              ),
          },
          {
            title: "来源",
            dataIndex: "source",
            width: 120,
            render: (_, row) =>
              row.source === "local" ? (
                <Tag color="purple">{row.storage || "本地文件"}</Tag>
              ) : (
                <Tag color="blue">远程缓存</Tag>
              ),
          },
          {
            title: "构建号 / 镜像站",
            width: 220,
            render: (_, row) =>
              row.source === "local" ? (
                <span className="text-secondary">本地模板文件</span>
              ) : (
                <Space direction="vertical" size={0}>
                  <span>{row.build || "-"}</span>
                  <Tooltip title={row.server || "-"}>
                    <span className="text-secondary">{row.server || "-"}</span>
                  </Tooltip>
                </Space>
              ),
          },
          {
            title: "大小",
            dataIndex: "size",
            width: 100,
            render: (size: number) => formatSize(size),
          },
          {
            title: "创建时间",
            dataIndex: "created",
            width: 170,
            render: (created: number) => formatTime(created),
          },
          {
            title: "操作",
            width: 170,
            render: (_, row) => (
              <Space>
                <Tooltip
                  title={
                    allowCreate ? "" : "切换当前引擎为 LXC 后才能从镜像创建容器"
                  }
                >
                  <Button
                    type="link"
                    size="small"
                    icon={<PlusOutlined />}
                    disabled={!allowCreate}
                    onClick={() => setCreateImage(row)}
                  >
                    创建容器
                  </Button>
                </Tooltip>
                <Popconfirm
                  title={`删除镜像 ${row.name}？`}
                  description="仅删除镜像缓存 / 本地模板文件，不会删除已有容器；PVE 模板缓存中的文件会直接从宿主机删除。"
                  onConfirm={() => void remove(row.id)}
                >
                  <Button type="link" size="small" danger>
                    删除
                  </Button>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
        locale={{ emptyText: "暂无 LXC 镜像，先拉取或上传一个" }}
      />
      <LXCPullModal
        open={pullOpen}
        mirror={mirror?.mirror || ""}
        allowCreate={allowCreate}
        initial={pullInitial}
        onClose={() => {
          setPullOpen(false);
          setPullInitial(null);
        }}
        onTaskCreated={pullTask.open}
      />
      <TaskProgressModal
        taskId={pullTask.task?.taskId ?? null}
        title={pullTask.task?.title ?? ""}
        onClose={pullTask.close}
      />
      <LXCUploadModal
        open={uploadOpen}
        onClose={() => setUploadOpen(false)}
        onDone={() => void load(true)}
      />
      <LXCCreateModal
        image={createImage}
        onClose={() => setCreateImage(null)}
        onDone={() => void load()}
      />
    </>
  );
}
