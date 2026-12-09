/** 编排项目环境变量编辑 Tab（自 ComposeEditor.tsx 拆分） */
import { useCallback, useEffect, useState } from "react";
import { Button, Empty, Input, message } from "antd";
import type { CSSProperties } from "react";
import { SaveOutlined } from "@ant-design/icons";
import {
  getDockerComposeEnv,
  saveDockerComposeEnv,
} from "@/api/container_compose";
import type { DockerComposeEnv } from "@/types/container/response";
import { reportError } from "@/utils/error";

const textareaStyle: CSSProperties = {
  fontFamily: "Menlo, Consolas, 'Courier New', monospace",
  fontSize: 13,
  lineHeight: 1.6,
};

interface Props {
  project: string; /** 编排项目名称（必填） */
  endpoint?: string; /** 项目所属引擎端点（多引擎聚合时必传） */
}

export default function ComposeEnvTab({ project, endpoint }: Props) {
  const [env, setEnv] = useState<DockerComposeEnv | null>(null);
  const [envLoading, setEnvLoading] = useState(false);
  const [envContent, setEnvContent] = useState("");
  const [envSaving, setEnvSaving] = useState(false);

  const loadEnv = useCallback(async () => {
    if (!project) return;
    setEnvLoading(true);
    try {
      const res = await getDockerComposeEnv(project, endpoint);
      setEnv(res ?? null);
      setEnvContent(res?.content ?? "");
    } catch (e) {
      message.error(reportError(e, "读取环境变量失败"));
    } finally {
      setEnvLoading(false);
    }
  }, [project, endpoint]);

  // 首次挂载加载环境变量（自 ComposeEditor.tsx 拆分后补齐）
  useEffect(() => {
    loadEnv();
  }, [loadEnv]);

  const saveEnv = async () => {
    if (!project) return;
    setEnvSaving(true);
    try {
      const saved = await saveDockerComposeEnv(project, envContent, endpoint);
      setEnv(saved);
      message.success("环境变量已保存");
    } catch (e) {
      message.error(reportError(e, "保存环境变量失败"));
    } finally {
      setEnvSaving(false);
    }
  };

  return (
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
          title={env?.env_path || "未找到 .env 文件"}
          style={{ fontSize: 12 }}
        >
          {env?.env_path || "未找到 .env 文件（保存后自动创建）"}
        </span>
        <span style={{ flex: 1 }} />
        <Button
          size="small"
          type="primary"
          icon={<SaveOutlined />}
          loading={envSaving}
          onClick={saveEnv}
        >
          保存
        </Button>
      </div>
      <div
        style={{
          marginBottom: 8,
          color: "var(--text-2)",
          fontSize: 12,
        }}
      >
        <div>
          保存位置：编排文件同目录（项目根目录）的 .env，明文保存；
          {"#"} 开头为注释，KEY=VALUE 一行一个，写具体值（如
          DB_HOST=127.0.0.1），不使用 {"{"}VAR:{"{"}
          -default{"}"}
          {"}"} 插值写法。
        </div>
        <div>
          保存时会同步生成脱敏模板 {env?.example || ".env.example"}
          （仅键名、无真实值，供手工部署参考）。
          手动添加的服务与商店安装的服务共用本文件；若先由应用商店安装过，
          保存这里只覆盖同名键，其余键与注释原样保留。
        </div>
      </div>
      {envLoading ? (
        <Empty description="加载中..." image={Empty.PRESENTED_IMAGE_SIMPLE} />
      ) : (
        <Input.TextArea
          value={envContent}
          onChange={(e) => setEnvContent(e.target.value)}
          style={textareaStyle}
          autoSize={{ minRows: 14, maxRows: 30 }}
          placeholder={"# 在此编辑 .env，例如：\nDB_HOST=192.168.0.246"}
        />
      )}
    </div>
  );
}
