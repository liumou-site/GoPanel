/** LXC 专属镜像页：镜像加速 + 本地镜像列表（默认视图）+ 拉取 / 上传 / 创建容器；在线镜像索引点击弹出。 */
import { Button, Modal, Space, Table, message } from "antd";
import {
  CloudDownloadOutlined,
  CloudServerOutlined,
  CloudUploadOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import {
  getLXCImages,
  getLXCMirror,
  getLXCStorage,
  removeLXCImage,
} from "@/api/lxc_image";
import type {
  LXCImageEntry,
  LXCMirrorSettings,
  LXCPullImageOptions,
  LXCStorageSettings,
} from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import { useListPagination } from "./listPagination";
import LXCMirrorCard from "./LXCMirrorCard";
import LXCStorageCard from "./LXCStorageCard";
import { LXCIndexPanel } from "./LXCIndexPanel";
import { lxcImageColumns } from "./LXCImageColumns";
import { LXCPullModal } from "./LXCImageModals";
import { LXCCreateModal } from "./LXCCreateModal";
import { LXCUploadModal } from "./LXCUploadModal";
import TaskProgressModal from "./TaskProgressModal";

export default function LXCImagesTab({
  allowCreate = true,
}: {
  allowCreate?: boolean;
}) {
  const [rows, setRows] = useState<LXCImageEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [mirror, setMirror] = useState<LXCMirrorSettings | null>(null);
  const [storage, setStorage] = useState<LXCStorageSettings | null>(null);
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
      const [items, mirrorSettings, storageSettings] = await Promise.all([
        getLXCImages(refresh),
        getLXCMirror(),
        getLXCStorage(),
      ]);
      setRows(items);
      setMirror(mirrorSettings);
      setStorage(storageSettings);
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
      <LXCStorageCard settings={storage} />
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
        tableLayout="fixed"
        scroll={{ x: 1240 }}
        loading={loading}
        dataSource={rows}
        pagination={pagination(rows.length)}
        columns={lxcImageColumns({
          allowCreate,
          onCreate: setCreateImage,
          onRemove: (row) => void remove(row.id),
        })}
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
