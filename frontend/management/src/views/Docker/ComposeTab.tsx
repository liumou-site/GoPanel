/**
 * Docker 编排 Tab：左侧项目列表 + 右侧详情
 *
 * 右侧结构（参考效果图）：
 * - 顶部：容器表格（名称 / 状态 / 资源使用率 / 终端与日志快捷操作，不展示镜像地址）
 * - 底部：编排 YAML 编辑（保存）/ 编排日志 / 环境变量
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Empty, Space, Tag, message } from "antd";
import {
  DeleteOutlined,
  FolderOpenOutlined,
  FolderOutlined,
  LinkOutlined,
} from "@ant-design/icons";
import {
  dockerComposeAction,
  getDockerComposePorts,
  getDockerComposeProjects,
  type DockerComposePortLink,
} from "@/api/docker_compose";
import { getAccessSettings } from "@/api/access_settings";
import { buildPortAccessURL } from "@/utils/accessUrl";
import type { DockerComposeItem } from "@/types/docker/response";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import UninstallModal from "../Store/UninstallModal";
import ComposeContainers from "./ComposeContainers";
import ComposeCreateModal from "./ComposeCreateModal";
import ComposeProjectList from "./ComposeProjectList";
import ComposeRecreate from "./ComposeRecreate";
import { confirmComposeDelete } from "./composeDelete";
import { findStoreInstall, loadStoreInstalled } from "./composeStoreMatch";
import ComposeDirDrawer from "./ComposeDirDrawer";
import ComposeEditor from "./ComposeEditor";
import TaskProgressModal from "./TaskProgressModal";
import { statusMeta } from "./composeMeta";
import { useComposeFileJump } from "./useComposeFileJump";

export default function ComposeTab() {
  const [projects, setProjects] = useState<DockerComposeItem[]>([]);
  const [selected, setSelected] = useState<string>("");
  const [loading, setLoading] = useState(true);
  const [acting, setActing] = useState("");
  const [dirOpen, setDirOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  // 创建任务进度弹窗（任务 ID 非空时打开；关闭后刷新并选中新项目）
  const [createTask, setCreateTask] = useState<{
    name: string;
    taskId: string;
  } | null>(null);
  /** 商店已安装应用缓存：删除编排时判定是否改走应用卸载流程 */
  const [storeInstalled, setStoreInstalled] = useState<StoreInstalledItem[]>(
    [],
  );
  /** 当前要卸载的商店安装记录（非空即打开卸载弹窗） */
  const [uninstallRecord, setUninstallRecord] =
    useState<StoreInstalledItem | null>(null);
  /** 当前选中项目的宿主机映射访问端口（后端解析 compose YAML） */
  const [ports, setPorts] = useState<DockerComposePortLink[]>([]);
  /** 系统设置中的访问地址：端口跳转 URL 拼接基础（未配置回退当前主机） */
  const [accessAddress, setAccessAddress] = useState("");
  const jumpToFileManager = useComposeFileJump();

  const loadProjects = useCallback(async () => {
    setLoading(true);
    // 编排列表与商店已安装应用并行取回、同批 setState：避免「编排已渲染、
    // 商店列表还没到」的窗口里点删除误走默认分支而残留安装记录。
    const [composeRes, storeRes] = await Promise.allSettled([
      getDockerComposeProjects(),
      loadStoreInstalled(),
    ]);
    if (composeRes.status === "fulfilled") {
      const data = composeRes.value;
      setProjects(data ?? []);
      setSelected((cur) => {
        if (cur && (data ?? []).some((p) => p.name === cur)) return cur;
        return data && data.length > 0 ? data[0].name : "";
      });
    } else {
      reportError(composeRes.reason, "加载编排项目");
      setProjects([]);
    }
    if (storeRes.status === "fulfilled") {
      setStoreInstalled(storeRes.value);
    } else {
      // 商店列表失败：降级为「全部走默认删除」，只提示不阻断编排列表与删除操作
      setStoreInstalled([]);
      message.error(
        reportError(
          storeRes.reason,
          "加载已安装应用失败，删除编排将按普通编排处理",
        ),
      );
    }
    setLoading(false);
  }, []);

  useEffect(() => {
    loadProjects();
  }, [loadProjects]);

  // 读取访问地址配置（失败不影响编排列表，端口回退当前主机）
  useEffect(() => {
    getAccessSettings()
      .then((data) => setAccessAddress(data?.address || ""))
      .catch(() => setAccessAddress(""));
  }, []);

  // 切换项目时重新解析宿主机映射访问端口（商店应用在卡片侧已有访问地址，这里只展示自定义编排）
  const refreshPorts = useCallback((project: string) => {
    if (!project) {
      setPorts([]);
      return;
    }
    getDockerComposePorts(project)
      .then((list) => setPorts(list ?? []))
      .catch(() => setPorts([]));
  }, []);

  useEffect(() => {
    refreshPorts(selected);
  }, [selected, refreshPorts]);

  const handleAction = async (project: string, action: string) => {
    setActing(project + action);
    try {
      await dockerComposeAction(project, action);
      message.success("操作成功");
      loadProjects();
    } catch (e) {
      reportError(e, "编排操作");
    } finally {
      setActing("");
    }
  };

  const current = projects.find((p) => p.name === selected);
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

  return (
    <div style={{ display: "flex", gap: 16 }}>
      <ComposeProjectList
        projects={projects}
        selected={selected}
        loading={loading}
        onSelect={setSelected}
        onRefresh={loadProjects}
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
              {currentStoreInstall && <Tag color="blue">商店应用</Tag>}
            </Space>
          ) : (
            "编排详情"
          )
        }
        extra={
          current && (
            <Space>
              <Button
                size="small"
                icon={<FolderOpenOutlined />}
                onClick={() => setDirOpen(true)}
              >
                目录
              </Button>
              <Button
                size="small"
                icon={<FolderOutlined />}
                title="在文件管理中打开该编排目录"
                onClick={() => jumpToFileManager(current.name)}
              >
                文件管理
              </Button>
              {current.status !== "running" && (
                <Button
                  size="small"
                  type="primary"
                  loading={acting === current.name + "start"}
                  onClick={() => handleAction(current.name, "start")}
                >
                  启动
                </Button>
              )}
              {current.status === "running" && (
                <Button
                  size="small"
                  loading={acting === current.name + "stop"}
                  onClick={() => handleAction(current.name, "stop")}
                >
                  停止
                </Button>
              )}
              <ComposeRecreate
                key={current.name}
                project={current.name}
                onFinished={loadProjects}
              />
              <Button
                size="small"
                danger
                icon={<DeleteOutlined />}
                title={
                  currentStoreInstall
                    ? "该编排来自应用商店，将进入应用卸载流程"
                    : undefined
                }
                onClick={handleDelete}
              >
                删除
              </Button>
            </Space>
          )
        }
      >
        {!current ? (
          <Empty description="请选择左侧编排项目" />
        ) : (
          <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
            {/* 自定义编排的访问跳转条：商店应用在应用卡片侧已有访问地址，
                这里只对非商店项目展示 compose 中映射到宿主机的 http/https 端口 */}
            {!currentStoreInstall && ports.length > 0 && (
              <Space
                wrap
                style={{
                  padding: "8px 12px",
                  background: "rgb(var(--glass-rgb) / 0.55)",
                  borderRadius: 6,
                }}
              >
                <Space size={4}>
                  <LinkOutlined />
                  <span style={{ fontSize: 12, color: "var(--text-2)" }}>
                    访问地址
                  </span>
                </Space>
                {ports.map((p) => {
                  const url = buildPortAccessURL(
                    accessAddress,
                    p.host_port,
                    p.type,
                  );
                  if (!url) return null;
                  return (
                    <a
                      key={`${p.service}-${p.host_port}`}
                      href={url}
                      target="_blank"
                      rel="noreferrer noopener"
                      title={`${p.service}：打开 ${url}`}
                    >
                      <Tag color={p.type === "https" ? "green" : "blue"}>
                        {p.service}：{p.host_port}
                      </Tag>
                    </a>
                  );
                })}
              </Space>
            )}
            <ComposeContainers project={current.name} />
            <ComposeEditor
              project={current.name}
              onSaved={() => {
                loadProjects();
                refreshPorts(current.name);
              }}
            />
          </div>
        )}
      </Card>
      {current && (
        <ComposeDirDrawer
          open={dirOpen}
          project={current.name}
          onClose={() => setDirOpen(false)}
        />
      )}
      <ComposeCreateModal
        open={createOpen}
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
          loadProjects();
          if (name) setSelected(name);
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
  );
}
