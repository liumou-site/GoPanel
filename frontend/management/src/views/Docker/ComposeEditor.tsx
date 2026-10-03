/**
 * 编排项目编辑器：编排 YAML（保存）/ 编排日志 / 环境变量
 *
 * - 编排：可编辑 compose YAML，保存前后端会做 YAML 合法性校验并写回宿主机
 * - 日志：聚合项目下所有容器的日志（按容器分节）
 * - 环境变量：直接读写 compose 文件同目录下的 .env 文件（项目级），
 *   # 注释 + KEY=VALUE 一行一个（不使用 ${VAR:-default} 插值写法）
 */
import { useCallback, useEffect, useState } from "react";
import type { CSSProperties } from "react";
import { Button, Checkbox, Input, Tabs, Tooltip, message } from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import {
  getDockerComposeFile,
  getDockerComposeLogs,
  saveDockerComposeFile,
  type DockerComposeFile,
} from "@/api/docker_compose";
import { reportError } from "@/utils/error";
import ComposeEnvTab from "./ComposeEnvTab";
import ComposeUpdateModal from "./ComposeUpdateModal";

const textareaStyle: CSSProperties = {
  fontFamily: "Menlo, Consolas, 'Courier New', monospace",
  fontSize: 13,
  lineHeight: 1.6,
};

interface Props {
  project: string; /** 编排项目名称（必填） */
}

export default function ComposeEditor({ project }: Props) {
  const [yaml, setYaml] = useState<DockerComposeFile | null>(null);
  const [content, setContent] = useState("");
  const [saving, setSaving] = useState(false);
  const [logs, setLogs] = useState("");
  const [logsLoading, setLogsLoading] = useState(false);
  const [activeKey, setActiveKey] = useState("yaml");
  const [forcePull, setForcePull] = useState(false);
  /** 强制拉取更新创建的后台任务 ID（非空时打开进度弹窗） */
  const [updateTaskId, setUpdateTaskId] = useState<string | null>(null);

  const loadYaml = useCallback(async () => {
    if (!project) return;
    try {
      const file = await getDockerComposeFile(project);
      setYaml(file);
      setContent(file?.content ?? "");
    } catch (e) {
      reportError(e, "加载编排文件");
      setYaml(null);
      setContent("");
    }
  }, [project]);

  const loadLogs = useCallback(async () => {
    if (!project) return;
    setLogsLoading(true);
    try {
      const res = await getDockerComposeLogs(project, 200);
      setLogs(res?.logs ?? "");
    } catch (e) {
      message.error(reportError(e, "读取编排日志失败"));
    } finally {
      setLogsLoading(false);
    }
  }, [project]);

  useEffect(() => {
    setYaml(null);
    setContent("");
    setLogs("");
    loadYaml();
  }, [loadYaml]);

  const onTabChange = (key: string) => {
    setActiveKey(key);
    if (key === "logs" && !logs) loadLogs();
  };

  const save = async () => {
    if (!project) return;
    setSaving(true);
    try {
      const saved = await saveDockerComposeFile(project, content, forcePull);
      setYaml(saved);
      setContent(saved?.content ?? "");
      if (forcePull && saved?.task_id) {
        // 强制拉取更新已转为后台任务：立即返回任务 ID，弹窗展示实时拉取进度
        setUpdateTaskId(saved.task_id);
        message.info("已创建更新任务：镜像拉取在后台执行，弹窗可查看实时进度");
      } else {
        message.success("编排文件已保存");
      }
    } catch (e) {
      message.error(
        reportError(e, forcePull ? "创建编排更新任务失败" : "保存编排文件失败"),
      );
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="compose-editor">
      <Tabs
        activeKey={activeKey}
        onChange={onTabChange}
        size="small"
        items={[
          {
            key: "yaml",
            label: "编排",
            children: (
              <div>
                <div
                  style={{
                    marginBottom: 8,
                    display: "flex",
                    alignItems: "center",
                    gap: 8,
                  }}
                >
                  <span
                    className="compose-editor-path"
                    title={yaml?.config_file}
                  >
                    {yaml?.config_file || "未找到编排配置文件"}
                  </span>
                  <span style={{ flex: 1 }} />
                  <Tooltip title="勾选后保存会创建后台任务：先逐镜像拉取最新镜像（实时展示逐层进度），再执行 docker compose up -d --force-recreate 重建容器；任务在后台执行，可在弹窗或任务中心随时查看进度">
                    <Checkbox
                      checked={forcePull}
                      onChange={(e) => setForcePull(e.target.checked)}
                      style={{ fontSize: 12 }}
                    >
                      强制拉取新镜像
                    </Checkbox>
                  </Tooltip>
                  <Button
                    size="small"
                    type="primary"
                    icon={<SaveOutlined />}
                    loading={saving}
                    onClick={save}
                  >
                    {forcePull ? "保存并更新" : "保存"}
                  </Button>
                </div>
                <Input.TextArea
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  style={textareaStyle}
                  autoSize={{ minRows: 14, maxRows: 30 }}
                  placeholder="# 在此编辑 docker-compose YAML..."
                />
              </div>
            ),
          },
          {
            key: "logs",
            label: "日志",
            children: (
              <div>
                <div style={{ marginBottom: 8, textAlign: "right" }}>
                  <Button
                    size="small"
                    icon={<ReloadOutlined />}
                    loading={logsLoading}
                    onClick={loadLogs}
                  >
                    刷新
                  </Button>
                </div>
                <pre className="docker-log-viewer compose-log-viewer">
                  {logs || "暂无日志"}
                </pre>
              </div>
            ),
          },
          {
            key: "env",
            label: "环境变量",
            children: <ComposeEnvTab project={project} />,
          },
        ]}
      />
      <ComposeUpdateModal
        taskId={updateTaskId}
        project={project}
        onClose={() => setUpdateTaskId(null)}
      />
    </div>
  );
}
