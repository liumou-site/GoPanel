/**
 * Docker 编排 Tab：左侧项目列表 + 右侧详情
 *
 * 右侧结构（参考效果图）：
 * - 顶部：容器表格（名称 / 状态 / 资源使用率 / 终端与日志快捷操作，不展示镜像地址）
 * - 底部：编排 YAML 编辑（保存）/ 编排日志 / 环境变量
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
  Card,
  Checkbox,
  Empty,
  Modal,
  Space,
  Tag,
  message,
} from "antd";
import {
  DeleteOutlined,
  FolderOpenOutlined,
  FolderOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  deleteDockerCompose,
  dockerComposeAction,
  getDockerComposeProjects,
} from "@/api/docker_compose";
import type { DockerComposeItem } from "@/types/docker/response";
import { formatRelativeTime } from "@/utils/format";
import { reportError } from "@/utils/error";
import ComposeContainers from "./ComposeContainers";
import ComposeDirDrawer from "./ComposeDirDrawer";
import ComposeEditor from "./ComposeEditor";
import { useComposeFileJump } from "./useComposeFileJump";

const statusMeta: Record<string, { color: string; label: string }> = {
  running: { color: "green", label: "运行中" },
  stopped: { color: "default", label: "已停止" },
  partial: { color: "orange", label: "部分运行" },
};

export default function ComposeTab() {
  const [projects, setProjects] = useState<DockerComposeItem[]>([]);
  const [selected, setSelected] = useState<string>("");
  const [loading, setLoading] = useState(true);
  const [acting, setActing] = useState("");
  const [dirOpen, setDirOpen] = useState(false);
  const jumpToFileManager = useComposeFileJump();

  const loadProjects = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getDockerComposeProjects();
      setProjects(data ?? []);
      setSelected((cur) => {
        if (cur && (data ?? []).some((p) => p.name === cur)) return cur;
        return data && data.length > 0 ? data[0].name : "";
      });
    } catch (e) {
      reportError(e, "加载编排项目");
      setProjects([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadProjects();
  }, [loadProjects]);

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

  /** 删除编排：清理容器 + 删除编排文件；面板管理的编排可勾选删除编排目录 */
  const removeDirRef = useRef(false);
  const confirmDelete = (project: DockerComposeItem) => {
    removeDirRef.current = false;
    Modal.confirm({
      title: `确认删除编排「${project.name}」？`,
      icon: <DeleteOutlined />,
      content: (
        <div>
          <p>
            面板将停止并删除该项目下所有容器（等效 docker compose stop +
            rm），并删除编排配置文件。
          </p>
          {project.is_managed ? (
            <>
              <p>该编排由面板管理，可一并删除编排目录（含数据，不可恢复）。</p>
              <Checkbox
                defaultChecked={false}
                onChange={(e) => {
                  removeDirRef.current = e.target.checked;
                }}
              >
                同时删除编排目录
              </Checkbox>
            </>
          ) : (
            <p>
              该编排为外部导入，仅删除容器与编排文件，目录内其他文件保持不变。
            </p>
          )}
        </div>
      ),
      okText: "确认删除",
      okButtonProps: { danger: true },
      cancelText: "取消",
      onOk: async () => {
        setActing(project.name + "delete");
        try {
          await deleteDockerCompose(project.name, removeDirRef.current);
          message.success("编排已删除");
          setSelected("");
          loadProjects();
        } catch (e) {
          message.error(reportError(e, "删除编排失败"));
        } finally {
          setActing("");
        }
      },
    });
  };

  const current = projects.find((p) => p.name === selected);

  return (
    <div style={{ display: "flex", gap: 16 }}>
      {/* 左侧项目列表 */}
      <Card
        size="small"
        style={{
          width: 320,
          flexShrink: 0,
          maxHeight: "calc(100vh - 200px)",
          overflow: "auto",
        }}
        title="编排项目"
        extra={
          <Button
            size="small"
            icon={<ReloadOutlined />}
            onClick={loadProjects}
            loading={loading}
          />
        }
      >
        {projects.length === 0 && !loading && (
          <Empty description="暂无编排项目" />
        )}
        {projects.map((p) => {
          const meta = statusMeta[p.status] || {
            color: "default",
            label: p.status,
          };
          const active = selected === p.name;
          return (
            <div
              key={p.name}
              onClick={() => setSelected(p.name)}
              style={{
                padding: "10px 12px",
                marginBottom: 8,
                borderRadius: 6,
                cursor: "pointer",
                border: `1px solid ${active ? "var(--accent)" : "var(--glass-border)"}`,
                background: active ? "rgba(0,165,239,0.08)" : "transparent",
              }}
            >
              <div style={{ fontWeight: 600, marginBottom: 4 }}>{p.name}</div>
              <div style={{ fontSize: 12, color: "var(--text-2)" }}>
                {p.running_count}/{p.container_count} 容器
                {p.created_at > 0 &&
                  ` · 更新于 ${formatRelativeTime(p.created_at)}`}
              </div>
              <Tag color={meta.color} style={{ marginTop: 6 }}>
                {meta.label}（{p.running_count}/{p.container_count}）
              </Tag>
            </div>
          );
        })}
      </Card>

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
              <Button
                size="small"
                danger
                icon={<DeleteOutlined />}
                loading={acting === current.name + "delete"}
                onClick={() => confirmDelete(current)}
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
            <ComposeContainers project={current.name} />
            <ComposeEditor project={current.name} />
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
    </div>
  );
}
