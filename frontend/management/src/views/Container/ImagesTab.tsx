/** Docker 镜像标签页：列表筛选 + 拉取 + 上传导入 + 清理 + 删除 + 更新检测/拉取 + 详情 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Input, Select, Space, Table, message } from "antd";
import {
  CloudDownloadOutlined,
  CloudUploadOutlined,
  ClearOutlined,
  ReloadOutlined,
  SearchOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import {
  checkDockerImageUpdates,
  getDockerImageDetail,
  getDockerImages,
  removeDockerImage,
  updateDockerImage,
} from "@/api/container";
import type { DockerImageDetail } from "@/types/container/detail";
import type {
  DockerImageItem,
  DockerImageUpdateCheck,
} from "@/types/container/response";
import EngineScopeTip from "./EngineScopeTip";
import { ImagesColumns } from "./ImagesColumns";
import ImageDetailDrawer from "./ImageDetailDrawer";
import CleanImagesModal from "./CleanImagesModal";
import UploadImageModal from "./UploadImageModal";
import PullImageModal from "./PullImageModal";
import TaskProgressModal from "./TaskProgressModal";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import { useListPagination } from "./listPagination";
import "./container.css";

export default function ImagesTab() {
  const [rows, setRows] = useState<DockerImageItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  // 悬空筛选：true=仅悬空镜像（未打标签）/ false=仅已打标签 / 空=全部
  const [dangling, setDangling] = useState<string>("");
  const [pullOpen, setPullOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [cleanOpen, setCleanOpen] = useState(false);
  // 更新检测结果（镜像 ID → 检测条目）与正在进行的拉取任务
  const [updates, setUpdates] = useState<
    Record<string, DockerImageUpdateCheck>
  >({});
  const [checking, setChecking] = useState(false);
  // 镜像详情抽屉（ISSUE #11）：点击标签按需 inspect 单个镜像
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DockerImageDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  // 受控分页：antd 默认在总数较小时隐藏「每页条数」选择器（ISSUE #262）
  const { resetPage, pagination } = useListPagination("个镜像");

  const load = useCallback(
    async (n = name, d = dangling) => {
      setLoading(true);
      try {
        setRows(await getDockerImages({ name: n, dangling: d || undefined }));
      } catch (err) {
        message.error(reportError(err, "加载镜像失败"));
      } finally {
        setLoading(false);
      }
    },
    [name, dangling],
  );

  // 拉取更新 / 清理镜像的后台任务：弹窗 → 进度弹窗轮询（关闭后刷新列表）
  const updateTask = useBackgroundTask(load);

  useEffect(() => {
    load("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const removeImage = async (id: string) => {
    try {
      await removeDockerImage(id);
      message.success("删除成功");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  /** 与远端仓库对比全部带标签镜像的摘要（单个失败不阻断，原因落在条目里） */
  const checkUpdates = async () => {
    setChecking(true);
    try {
      const results = await checkDockerImageUpdates();
      setUpdates(Object.fromEntries(results.map((r) => [r.id, r])));
      // 只说数量，不下「已是最新」的结论：能确定「摘要不一致」的是后端比对，
      // 而检测失败的条目本来就没结论 —— 逐条原文（含引擎报错）在状态列的悬浮里
      const outdated = results.filter((r) => r.has_update).length;
      const failed = results.filter((r) => r.reason).length;
      const same = results.length - outdated - failed;
      message.info(
        `检测完成（共 ${results.length} 个）：摘要不一致 ${outdated} 个` +
          `，摘要一致 ${same} 个，未能完成检测 ${failed} 个`,
      );
    } catch (err) {
      message.error(reportError(err, "检查更新失败"));
    } finally {
      setChecking(false);
    }
  };

  /** 拉取镜像更新：创建后台任务并弹窗展示逐层进度 */
  const startUpdate = async (r: DockerImageItem) => {
    try {
      const { task_id } = await updateDockerImage(r.id);
      // 旧的检测结果已失效（拉取后镜像可能已是最新），移除待任务完成后重查
      setUpdates((prev) => {
        const next = { ...prev };
        delete next[r.id];
        return next;
      });
      updateTask.open(task_id, `更新镜像：${r.tags?.[0] || r.id}`);
    } catch (err) {
      message.error(reportError(err, "创建镜像更新任务失败"));
    }
  };

  /** 打开镜像详情抽屉（失败时关闭并提示原因） */
  const showDetail = async (r: DockerImageItem) => {
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    try {
      // 优先用标签查询（可读性好），无标签时退回镜像 ID
      setDetail(await getDockerImageDetail(r.tags?.[0] || r.id));
    } catch (err) {
      message.error(reportError(err, "加载镜像详情失败"));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  const columns = ImagesColumns({
    onView: showDetail,
    onRemove: removeImage,
    onUpdate: startUpdate,
    updates,
  });

  return (
    <div>
      <EngineScopeTip />
      <Space className="docker-filter-bar">
        <Input
          prefix={<SearchOutlined />}
          placeholder="按镜像名称筛选"
          value={name}
          onChange={(e) => setName(e.target.value)}
          onPressEnter={() => {
            resetPage();
            load();
          }}
          style={{ width: 240 }}
        />
        <Select
          value={dangling}
          style={{ width: 140 }}
          onChange={(v) => {
            setDangling(v);
            resetPage();
            load(name, v);
          }}
          options={[
            { value: "", label: "全部镜像" },
            { value: "true", label: "悬空镜像" },
            { value: "false", label: "已打标签" },
          ]}
        />
        <Button
          onClick={() => {
            resetPage();
            load();
          }}
        >
          查询
        </Button>
        <Button
          type="primary"
          icon={<CloudDownloadOutlined />}
          onClick={() => setPullOpen(true)}
        >
          拉取
        </Button>
        <Button
          icon={<CloudUploadOutlined />}
          onClick={() => setImportOpen(true)}
        >
          上传镜像
        </Button>
        <Button
          icon={<SyncOutlined />}
          loading={checking}
          onClick={checkUpdates}
        >
          检查更新
        </Button>
        <Button
          danger
          icon={<ClearOutlined />}
          onClick={() => setCleanOpen(true)}
        >
          清理镜像
        </Button>
        <Button icon={<ReloadOutlined />} onClick={() => load()}>
          刷新
        </Button>
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        pagination={pagination(rows.length)}
      />
      <ImageDetailDrawer
        open={detailOpen}
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetailOpen(false)}
      />
      <PullImageModal
        open={pullOpen}
        onCancel={() => setPullOpen(false)}
        onTaskCreated={updateTask.open}
      />
      <UploadImageModal
        open={importOpen}
        onCancel={() => setImportOpen(false)}
        onDone={() => {
          setImportOpen(false);
          load();
        }}
      />
      <CleanImagesModal
        open={cleanOpen}
        onCancel={() => setCleanOpen(false)}
        onTaskCreated={updateTask.open}
      />
      <TaskProgressModal
        taskId={updateTask.task?.taskId ?? null}
        title={updateTask.task?.title ?? ""}
        onClose={updateTask.close}
      />
    </div>
  );
}
