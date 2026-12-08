/** 已安装应用环境变量编辑弹窗（.env）
 *  二进制应用由 systemd 管理：单元启动前自动加载 .env（EnvironmentFile），
 *  保存后若服务运行中面板自动重启使新变量生效。 */
import { Alert, Button, Input, Modal, Space, Spin, Typography } from "antd";
import { useEffect, useState } from "react";
import { message } from "antd";
import {
  getStoreInstalledEnv,
  saveStoreInstalledEnv,
} from "@/api/storeInstalled";
import type { StoreInstalledEnv } from "@/types/store/response";
import { reportError } from "@/utils/error";

interface Props {
  /** 安装记录 ID（非空时弹窗打开并加载） */
  installedId: number | null;
  onClose: () => void;
  /** 保存成功后回调（父组件可刷新详情） */
  onSaved?: () => void;
}

export default function EnvEditModal({ installedId, onClose, onSaved }: Props) {
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [env, setEnv] = useState<StoreInstalledEnv | null>(null);
  const [content, setContent] = useState("");

  useEffect(() => {
    if (installedId == null) {
      return;
    }
    setLoading(true);
    getStoreInstalledEnv(installedId)
      .then((data) => {
        setEnv(data);
        setContent(data.content);
      })
      .catch((err) => message.error(reportError(err, "读取变量文件失败")))
      .finally(() => setLoading(false));
  }, [installedId]);

  const handleSave = async () => {
    if (installedId == null) {
      return;
    }
    setSaving(true);
    try {
      await saveStoreInstalledEnv(installedId, content);
      message.success(
        env?.active
          ? "变量已保存，服务已自动重启生效"
          : "变量已保存（服务未运行，下次启动时生效）",
      );
      onSaved?.();
      onClose();
    } catch (err) {
      message.error(reportError(err, "保存变量文件失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      open={installedId != null}
      title="编辑环境变量（.env）"
      width={720}
      onCancel={onClose}
      destroyOnHidden
      footer={
        <Space>
          {env?.example ? (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              保存后服务自动重启（运行中时）
            </Typography.Text>
          ) : null}
          <Button onClick={onClose}>取消</Button>
          <Button
            type="primary"
            loading={saving}
            disabled={loading}
            onClick={handleSave}
          >
            保存并生效
          </Button>
        </Space>
      }
    >
      <Spin spinning={loading}>
        {env ? (
          <>
            {env.type === "package" ? (
              <Alert
                type="warning"
                showIcon
                style={{ marginBottom: 12 }}
                title="原生包应用：.env 不会被包自带服务单元加载"
                description="此处仅作配置记录，修改不会重启服务；如需调整服务参数，请编辑包自带的 systemd 配置或 drop-in。"
              />
            ) : env.active && env.type === "binary" ? (
              <Alert
                type="info"
                showIcon
                style={{ marginBottom: 12 }}
                title={`服务 ${env.service} 正在运行：保存后会自动重启以加载新变量`}
              />
            ) : env.type === "binary" ? (
              <Alert
                type="warning"
                showIcon
                style={{ marginBottom: 12 }}
                title={`服务 ${env.service} 未运行：新变量在下次启动时生效`}
              />
            ) : null}
            <Typography.Paragraph
              type="secondary"
              style={{ marginBottom: 8, fontSize: 12 }}
            >
              变量文件：{env.env_file}（KEY=VALUE 行；# 开头为注释）
            </Typography.Paragraph>
            <Input.TextArea
              value={content}
              onChange={(e) => setContent(e.target.value)}
              autoSize={{ minRows: 12, maxRows: 22 }}
              style={{
                fontFamily: "ui-monospace, SFMono-Regular, Consolas, monospace",
                fontSize: 12,
              }}
              placeholder={"# 示例\nKEY=VALUE\n"}
            />
            {env.example ? (
              <div
                style={{
                  marginTop: 8,
                  padding: "8px 12px",
                  borderRadius: 6,
                  background: "var(--glass-bg-strong)",
                }}
              >
                <Typography.Text
                  type="secondary"
                  style={{ fontSize: 12, display: "block", marginBottom: 4 }}
                >
                  参考模板（.env.example，安装时生成，不含真实值）：
                </Typography.Text>
                <pre
                  style={{
                    margin: 0,
                    whiteSpace: "pre-wrap",
                    fontSize: 12,
                    maxHeight: 140,
                    overflow: "auto",
                  }}
                >
                  {env.example}
                </pre>
              </div>
            ) : null}
          </>
        ) : null}
      </Spin>
    </Modal>
  );
}
