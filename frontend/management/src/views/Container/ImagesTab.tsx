/** Docker 镜像标签页：列表筛选 + 拉取 + 上传导入 + 清理 + 删除 + 更新检测/拉取 + 详情 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useRef, useState } from "react";
import { Table, message } from "antd";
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
import { ImagesColumns } from "./ImagesColumns";
import ImagesToolbar from "./ImagesToolbar";
import LXCImagesTab from "./LXCImagesTab";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import { useListPagination } from "./listPagination";
import ImagesTabModals from "./ImagesTabModals";
import ImagesOpsModals from "./ImagesOpsModals";
import { startImageExport, startImageScan } from "./imageOpsActions";
import { useContainerCapabilities } from "./useContainerCapabilities";
import { canSyncImage, useImageSync } from "./useImageSync";
import ImagesSyncPanel from "./ImagesSyncPanel";
import "./container.css";

export default function ImagesTab({
  defaultEngine = "",
}: {
  /** 当前纳管引擎类型：列表筛选默认跟随它，引擎切换后自动同步重置 */
  defaultEngine?: string;
} = {}) {
  const [rows, setRows] = useState<DockerImageItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  // 悬空筛选：true=仅悬空镜像（未打标签）/ false=仅已打标签 / 空=全部
  const [dangling, setDangling] = useState<string>("");
  // 引擎归属筛选：默认跟随当前纳管引擎，留空为「全部引擎」聚合视图
  const [engine, setEngine] = useState<string>(defaultEngine || "");
  const [pullOpen, setPullOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [buildOpen, setBuildOpen] = useState(false);
  const [cleanOpen, setCleanOpen] = useState(false);
  // 更新检测结果（引擎端点 + 镜像 ID → 检测条目）与正在进行的拉取任务
  const [updates, setUpdates] = useState<
    Record<string, DockerImageUpdateCheck>
  >({});
  // 镜像导出任务（后台生成 tar，弹窗展示进度，成功后可下载）
  const [exportTask, setExportTask] = useState<{
    id: string;
    title: string;
  } | null>(null);
  const [checking, setChecking] = useState(false);
  // 镜像详情抽屉（ISSUE #11）：点击标签按需 inspect 单个镜像
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DockerImageDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  // 受控分页：antd 默认在总数较小时隐藏「每页条数」选择器（ISSUE #262）
  const { resetPage, pagination } = useListPagination("个镜像");

  const lxcMode = engine === "lxc";
  const load = useCallback(
    async (n = name, d = dangling, eng = engine) => {
      // LXC 镜像走独立列表，不能落到 Docker Engine API。
      if (eng === "lxc") {
        setLoading(false);
        return;
      }
      setLoading(true);
      try {
        setRows(
          await getDockerImages({
            name: n,
            dangling: d || undefined,
            engine: eng || undefined,
          }),
        );
      } catch (err) {
        message.error(reportError(err, "加载镜像失败"));
      } finally {
        setLoading(false);
      }
    },
    [name, dangling, engine],
  );

  // 拉取更新 / 清理镜像的后台任务：弹窗 → 进度弹窗轮询（关闭后刷新列表）
  const updateTask = useBackgroundTask(load);
  // 构建 / 漏洞扫描的后台任务共用同一个进度弹窗
  const opsTask = useBackgroundTask(load);
  const capabilities = useContainerCapabilities(engine);
  const canBuild = capabilities.can("image.build");
  const canScan = capabilities.can("image.scan");
  // 跨引擎同步：仅多 Docker 兼容引擎时可用，使用独立任务进度。
  const sync = useImageSync(load);

  useEffect(() => {
    load("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // 当前纳管引擎切换后（含商店纳管等未走引擎 Tab 的路径），列表默认范围
  // 跟随新引擎重置并重新拉取；用户手动改过的筛选在下一次切换前保留。
  const engineSynced = useRef(false);
  useEffect(() => {
    const kind = defaultEngine || "";
    if (!engineSynced.current) {
      engineSynced.current = true;
      return;
    }
    setEngine(kind);
    resetPage();
    load(name, dangling, kind);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaultEngine]);

  /** 聚合列表里镜像 ID 可能跨引擎重复，行键必须带 endpoint。 */
  const imageKey = (r: DockerImageItem) => `${r.endpoint || ""}::${r.id}`;

  const removeImage = async (r: DockerImageItem) => {
    try {
      await removeDockerImage(r.id, r.endpoint);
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
      // 聚合列表按 endpoint 分组检测；每组的引擎端点在结果里回填，避免同名镜像串台
      const endpoints = [
        ...new Set(rows.map((r) => r.endpoint).filter(Boolean)),
      ];
      const groups = endpoints.length ? endpoints : [undefined];
      const batches = await Promise.all(
        groups.map((ep) => checkDockerImageUpdates(undefined, ep)),
      );
      const results = batches.flat();
      setUpdates(
        Object.fromEntries(
          results.map((r) => [`${r.endpoint || ""}::${r.id}`, r]),
        ),
      );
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
      const { task_id } = await updateDockerImage(r.id, r.endpoint);
      // 旧的检测结果已失效（拉取后镜像可能已是最新），移除待任务完成后重查
      setUpdates((prev) => {
        const next = { ...prev };
        delete next[imageKey(r)];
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
      setDetail(await getDockerImageDetail(r.tags?.[0] || r.id, r.endpoint));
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
    onExport: (r) => startImageExport(r, setExportTask),
    onSync: (r) => sync.openFor([r]),
    onScan: canScan ? (r) => startImageScan(r, opsTask.open) : undefined,
    canSync: sync.hasMultiple,
    updates,
  });

  return (
    <div>
      <ImagesToolbar
        name={name}
        onNameChange={setName}
        dangling={dangling}
        onDanglingChange={(v) => {
          setDangling(v);
          resetPage();
          load(name, v, engine);
        }}
        engine={engine}
        lxcMode={lxcMode}
        onEngineChange={(v) => {
          setEngine(v);
          resetPage();
          // 切到 LXC 时由 LXCImagesTab 自行加载，不再请求 Docker 镜像接口。
          if (v !== "lxc") {
            load(name, dangling, v);
          }
        }}
        onSearch={() => {
          resetPage();
          load();
        }}
        onPull={() => setPullOpen(true)}
        onImport={() => setImportOpen(true)}
        onBuild={() => setBuildOpen(true)}
        buildDisabled={!canBuild}
        onCheck={checkUpdates}
        checking={checking}
        onClean={() => setCleanOpen(true)}
        onRefresh={() => load()}
      />
      {lxcMode ? (
        <LXCImagesTab allowCreate={false} />
      ) : (
        <Table
          rowKey={imageKey}
          rowSelection={{
            selectedRowKeys: sync.selected.map(imageKey),
            onChange: (_, records) =>
              sync.setSelected(records as DockerImageItem[]),
            getCheckboxProps: (record) => ({
              disabled: !canSyncImage(record),
            }),
          }}
          loading={loading}
          columns={columns}
          dataSource={rows}
          size="small"
          pagination={pagination(rows.length)}
        />
      )}
      <ImagesTabModals
        detail={detail}
        detailOpen={detailOpen}
        detailLoading={detailLoading}
        onCloseDetail={() => setDetailOpen(false)}
        pullOpen={pullOpen}
        onClosePull={() => setPullOpen(false)}
        importOpen={importOpen}
        onCloseImport={() => setImportOpen(false)}
        onImported={() => {
          setImportOpen(false);
          load();
        }}
        cleanOpen={cleanOpen}
        onCloseClean={() => setCleanOpen(false)}
        onTaskCreated={updateTask.open}
        updateTask={updateTask.task}
        onCloseUpdateTask={updateTask.close}
        exportTask={exportTask}
        onCloseExportTask={() => {
          setExportTask(null);
          load();
        }}
      />
      <ImagesOpsModals
        buildOpen={buildOpen}
        engine={engine}
        onCloseBuild={() => setBuildOpen(false)}
        onTaskCreated={opsTask.open}
        taskId={opsTask.task?.taskId ?? null}
        taskTitle={opsTask.task?.title ?? ""}
        onCloseTask={opsTask.close}
      />
      <ImagesSyncPanel sync={sync} />
    </div>
  );
}
