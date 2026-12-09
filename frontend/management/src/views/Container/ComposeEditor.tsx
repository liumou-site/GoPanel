/**
 * 编排项目编辑器：编排 YAML（保存）/ 编排日志 / 环境变量
 *
 * - 编排：可编辑 compose YAML，保存前后端会做 YAML 合法性校验并写回宿主机
 * - 日志：实时流聚合项目下所有容器的日志（每行带 [容器名] 前缀，支持时间范围 / 行数 / 追踪）
 * - 环境变量：直接读写 compose 文件同目录下的 .env 文件（项目级），
 *   # 注释 + KEY=VALUE 一行一个（不使用 ${VAR:-default} 插值写法）
 */
import { useCallback, useEffect, useState } from "react";
import type { CSSProperties } from "react";
import { App, Button, Checkbox, Input, Tabs, Tooltip } from "antd";
import { SaveOutlined } from "@ant-design/icons";
import {
  getDockerComposeFile,
  recreateDockerCompose,
  saveDockerComposeFile,
  type DockerComposeFile,
} from "@/api/container_compose";
import { reportError } from "@/utils/error";
import CopyButton from "@/components/CopyButton";
import ContainerLogViewer from "./ContainerLogViewer";
import ComposeEnvTab from "./ComposeEnvTab";
import TaskProgressModal from "./TaskProgressModal";

const textareaStyle: CSSProperties = {
  fontFamily: "Menlo, Consolas, 'Courier New', monospace",
  fontSize: 13,
  lineHeight: 1.6,
};

interface Props {
  project: string; /** 编排项目名称（必填） */
  endpoint?: string; /** 项目所属引擎端点（多引擎聚合时必传） */
  /** 保存成功后的回调（普通保存 / 强制更新任务创建成功都会触发，用于刷新编排状态与访问端口） */
  onSaved?: () => void;
}

export default function ComposeEditor({ project, endpoint, onSaved }: Props) {
  const { modal, message } = App.useApp();
  const [yaml, setYaml] = useState<DockerComposeFile | null>(null);
  const [content, setContent] = useState("");
  const [saving, setSaving] = useState(false);
  const [activeKey, setActiveKey] = useState("yaml");
  const [forcePull, setForcePull] = useState(false);
  /** 强制拉取更新创建的后台任务 ID（非空时打开进度弹窗） */
  const [updateTaskId, setUpdateTaskId] = useState<string | null>(null);

  const loadYaml = useCallback(async () => {
    if (!project) return;
    try {
      const file = await getDockerComposeFile(project, endpoint);
      setYaml(file);
      setContent(file?.content ?? "");
    } catch (e) {
      reportError(e, "加载编排文件");
      setYaml(null);
      setContent("");
    }
  }, [project, endpoint]);

  useEffect(() => {
    setYaml(null);
    setContent("");
    loadYaml();
  }, [loadYaml]);

  const onTabChange = (key: string) => {
    setActiveKey(key);
  };

  const rebuild = async () => {
    const res = await recreateDockerCompose(project, false, endpoint);
    if (res?.task_id) {
      setUpdateTaskId(res.task_id);
      message.info("已创建重建任务：后台正在重建容器，弹窗可查看实时进度");
      return;
    }
    message.warning("重建任务已提交，但未返回任务 ID，请到任务中心查看进度");
  };

  const promptRebuild = () => {
    modal.confirm({
      title: "是否立即重建容器？",
      content:
        "编排文件已保存。配置修改需要重建容器后才会生效；重建会强制重新创建本项目容器，期间服务会短暂中断。",
      okText: "立即重建",
      cancelText: "仅保存",
      onOk: async () => {
        try {
          await rebuild();
        } catch (e) {
          message.error(reportError(e, "创建重建任务失败"));
          throw e;
        }
      },
    });
  };

  const save = async () => {
    if (!project) return;
    setSaving(true);
    try {
      const saved = await saveDockerComposeFile(
        project,
        content,
        forcePull,
        endpoint,
      );
      setYaml(saved);
      setContent(saved?.content ?? "");
      if (forcePull && saved?.task_id) {
        // 强制拉取更新已转为后台任务：立即返回任务 ID，弹窗展示实时拉取进度
        setUpdateTaskId(saved.task_id);
        message.info("已创建更新任务：镜像拉取在后台执行，弹窗可查看实时进度");
      } else {
        message.success("编排文件已保存");
        // 普通保存只写回 YAML，不重建容器；提示用户选择是否立即让配置生效
        if (!forcePull) promptRebuild();
      }
      // 保存后通知父级刷新编排状态（容器数 / 运行状态）与访问端口
      onSaved?.();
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
                  <CopyButton
                    size="small"
                    label="YAML"
                    getText={() => content}
                    disabled={!content}
                  />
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
            // 懒挂载：切到日志 Tab 才建立 WS 流连接
            children:
              activeKey === "logs" ? (
                <ContainerLogViewer
                  type="compose"
                  target={project}
                  endpoint={endpoint}
                  title={project}
                />
              ) : null,
          },
          {
            key: "env",
            label: "环境变量",
            children: <ComposeEnvTab project={project} endpoint={endpoint} />,
          },
        ]}
      />
      <TaskProgressModal
        taskId={updateTaskId}
        title={`更新编排：${project}`}
        onClose={() => {
          setUpdateTaskId(null);
          // 重建任务关闭后再次刷新，确保列表与访问端口反映最新容器状态
          onSaved?.();
        }}
      />
    </div>
  );
}
