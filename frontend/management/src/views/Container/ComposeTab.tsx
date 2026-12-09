/**
 * Docker 编排 Tab：左侧项目列表 + 右侧详情。列表按引擎聚合 / 筛选，
 * 每个项目的启停、文件、日志、环境变量、重建、删除都落到其所属引擎端点。
 */
import { useEffect, useState } from "react";
import { Card, Empty, Space, Tag, message } from "antd";
import {
  dockerComposeAction,
  getDockerComposePorts,
  type DockerComposePortLink,
} from "@/api/container_compose";
import { getAccessSettings } from "@/api/access_settings";
import type { DockerComposeItem } from "@/types/container/response";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import UninstallModal from "../Store/UninstallModal";
import ComposeContainers from "./ComposeContainers";
import ComposeCreateModal from "./ComposeCreateModal";
import ComposeProjectList, { composeProjectKey } from "./ComposeProjectList";
import ComposeDetailActions from "./ComposeDetailActions";
import { confirmComposeDelete } from "./composeDelete";
import { findStoreInstall } from "./composeStoreMatch";
import ComposeDirDrawer from "./ComposeDirDrawer";
import ComposeEditor from "./ComposeEditor";
import EngineScopeTip from "./EngineScopeTip";
import TaskProgressModal from "./TaskProgressModal";
import { statusMeta } from "./composeMeta";
import { useComposeFileJump } from "./useComposeFileJump";
import { composeCreateTarget, useComposeProjects } from "./useComposeProjects";

export default function ComposeTab() {
  const { projects, storeInstalled, engine, setEngine, loading, loadProjects } =
    useComposeProjects();
  /** 选中项目主键：endpoint::name（同名项目跨引擎时区分） */
  const [selected, setSelected] = useState<string>("");
  const [acting, setActing] = useState("");
  const [dirOpen, setDirOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  // 创建任务进度弹窗（任务 ID 非空时打开；关闭后刷新并选中新项目）
  const [createTask, setCreateTask] = useState<{
    name: string;
    taskId: string;
  } | null>(null);
  /** 当前要卸载的商店安装记录（非空即打开卸载弹窗） */
  const [uninstallRecord, setUninstallRecord] =
    useState<StoreInstalledItem | null>(null);
  /** 当前选中项目的宿主机映射访问端口（后端解析 compose YAML） */
  const [ports, setPorts] = useState<DockerComposePortLink[]>([]);
  /** 系统设置中的访问地址：端口跳转 URL 拼接基础（未配置回退当前主机） */
  const [accessAddress, setAccessAddress] = useState("");
  const jumpToFileManager = useComposeFileJump();

  const current = projects.find((p) => composeProjectKey(p) === selected);

  // 列表刷新 / 引擎切换后校正选中项：保持原选择，失效则落首项
  useEffect(() => {
    setSelected((cur) => {
      if (cur && projects.some((p) => composeProjectKey(p) === cur)) return cur;
      return projects.length > 0 ? composeProjectKey(projects[0]) : "";
    });
  }, [projects]);

  // 读取访问地址配置（失败不影响编排列表，端口回退当前主机）
  useEffect(() => {
    getAccessSettings()
      .then((data) => setAccessAddress(data?.address || ""))
      .catch(() => setAccessAddress(""));
  }, []);

  const refreshPorts = (project?: string, endpoint?: string) => {
    if (!project) {
      setPorts([]);
      return;
    }
    getDockerComposePorts(project, endpoint)
      .then((list) => setPorts(list ?? []))
      .catch(() => setPorts([]));
  };

  // 切换项目 / 刷新列表时重新解析宿主机映射访问端口（按项目所属引擎查询）
  useEffect(() => {
    refreshPorts(current?.name, current?.endpoint);
  }, [current?.name, current?.endpoint]);

  /** 引擎筛选变化：按新范围重新拉取列表 */
  const handleEngineChange = (value: string) => {
    setEngine(value);
    setSelected("");
    loadProjects(value);
  };

  const handleAction = async (project: DockerComposeItem, action: string) => {
    setActing(composeProjectKey(project) + action);
    try {
      await dockerComposeAction(project.name, action, project.endpoint);
      message.success("操作成功");
      loadProjects();
    } catch (e) {
      reportError(e, "编排操作");
    } finally {
      setActing("");
    }
  };

  // 命中商店安装记录 = 该编排来自应用商店（纯前端匹配，后端列表不下发来源）
  const currentStoreInstall = current
    ? findStoreInstall(current, storeInstalled)
    : undefined;

  /** 删除分流：商店编排走应用卸载（卸载接口会同步清理安装记录），其余走默认删除 */
  const handleDelete = () => {
    if (!current) return;
    if (currentStoreInstall) {
      setUninstallRecord(currentStoreInstall);
      return;
    }
    confirmComposeDelete(current, () => {
      setSelected("");
      loadProjects();
    });
  };

  // 新建编排的目标引擎：优先当前选中项目的端点，其次引擎类型，最后默认引擎
  const createTarget = composeCreateTarget(current, engine);

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
      <EngineScopeTip resources="编排项目" />
      <div style={{ display: "flex", gap: 16 }}>
        <ComposeProjectList
          projects={projects}
          selected={selected}
          loading={loading}
          engine={engine}
          onEngineChange={handleEngineChange}
          onSelect={setSelected}
          onRefresh={() => loadProjects(engine)}
          onCreate={() => setCreateOpen(true)}
        />

        {/* 右侧详情 */}
        <Card
          size="small"
          style={{ flex: 1, minWidth: 0 }}
          title={
            current ? (
              <Space>
                <span style={{ fontWeight: 600 }}>{current.name}</span>
                <Tag color={statusMeta[current.status]?.color || "default"}>
                  {statusMeta[current.status]?.label || current.status}
                </Tag>
                {current.engine && (
                  <Tag color="blue">
                    {composeCreateTarget(current, "").label}
                  </Tag>
                )}
                {currentStoreInstall && <Tag color="blue">商店应用</Tag>}
              </Space>
            ) : (
              "编排详情"
            )
          }
          extra={
            current && (
              <ComposeDetailActions
                current={current}
                storeInstall={currentStoreInstall}
                acting={acting}
                onDir={() => setDirOpen(true)}
                onJump={() => jumpToFileManager(current.name, current.endpoint)}
                onAction={(action) => handleAction(current, action)}
                onFinished={() => loadProjects()}
                onDelete={handleDelete}
              />
            )
          }
        >
          {!current ? (
            <Empty description="请选择左侧编排项目" />
          ) : (
            <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
              {/* 访问地址条并入容器表格头部（与「刷新」同排），不再单独占一行 */}
              <ComposeContainers
                project={current.name}
                endpoint={current.endpoint}
                ports={ports}
                accessAddress={accessAddress}
                proxyUrls={currentStoreInstall?.proxy_urls ?? []}
              />
              <ComposeEditor
                project={current.name}
                endpoint={current.endpoint}
                onSaved={() => {
                  loadProjects();
                  refreshPorts(current.name, current.endpoint);
                }}
              />
            </div>
          )}
        </Card>
        {current && (
          <ComposeDirDrawer
            open={dirOpen}
            project={current.name}
            endpoint={current.endpoint}
            onClose={() => setDirOpen(false)}
          />
        )}
        <ComposeCreateModal
          open={createOpen}
          endpoint={createTarget.endpoint}
          engine={engine}
          targetLabel={createTarget.label}
          onCancel={() => setCreateOpen(false)}
          onCreated={(name, taskId) => {
            setCreateOpen(false);
            setCreateTask({ name, taskId });
          }}
        />
        <TaskProgressModal
          taskId={createTask?.taskId ?? null}
          title={createTask ? `创建编排：${createTask.name}` : ""}
          onClose={() => {
            const name = createTask?.name;
            setCreateTask(null);
            void loadProjects(engine).then((list) => {
              const item = list.find((p) => p.name === name);
              if (item) setSelected(composeProjectKey(item));
            });
          }}
        />
        <UninstallModal
          open={!!uninstallRecord}
          record={uninstallRecord}
          onClose={() => setUninstallRecord(null)}
          onSuccess={() => {
            setUninstallRecord(null);
            setSelected("");
            loadProjects();
          }}
        />
      </div>
    </div>
  );
}
