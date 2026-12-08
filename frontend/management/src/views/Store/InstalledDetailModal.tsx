/** 已安装应用详情弹窗（自 InstalledPanel.tsx 拆分） */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Descriptions,
  message,
  Modal,
  Select,
  Space,
  Spin,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import {
  EditOutlined,
  ExportOutlined,
  FolderOpenOutlined,
} from "@ant-design/icons";
import type { StoreInstalledDetail } from "@/types/store/response";
import type { AiAccount } from "@/types/aiAsset";
import { getAiAccounts } from "@/api/aiAssets";
import { switchInstalledAIBinding } from "@/api/storeInstalled";
import { formatDateTime } from "@/utils/format";
import { storeVersionText } from "@/utils/storeChannel";
import { reportError } from "@/utils/error";
import CopyButton from "@/components/CopyButton";
import { normalizeExternalURL } from "./storeLinks";
import { openWorkDirInFileManager } from "./workDirJump";
import EnvEditModal from "./EnvEditModal";

interface Props {
  detail: StoreInstalledDetail | null; /** 已安装应用详情（必填，null 表示未加载） */
  loading: boolean; /** 加载中状态（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function InstalledDetailModal({
  detail,
  loading,
  onClose,
}: Props) {
  const [envEditing, setEnvEditing] = useState(false);
  const stackURL = normalizeExternalURL(detail?.repo_raw_url || "");
  /** 工作目录绝对路径优先，缺省退回相对路径（老记录未补字段时也能点） */
  const workDir = detail?.work_dir_abs || detail?.record?.work_dir || "";
  /** 二进制 / 原生包：配置内容为 systemd 单元而非 compose.yaml */
  const binary =
    detail?.record?.type === "binary" || detail?.record?.type === "package";

  const [aiAccounts, setAiAccounts] = useState<AiAccount[]>([]);
  const [selectedAI, setSelectedAI] = useState("");
  const [switching, setSwitching] = useState(false);
  useEffect(() => {
    if (!detail?.record?.id) return;
    getAiAccounts({ verified_only: true })
      .then((rows) => setAiAccounts(rows || []))
      .catch((err) => message.error(reportError(err, "加载 AI 平台账户失败")));
  }, [detail?.record?.id]);

  const handleSwitchAI = async () => {
    if (!detail?.record?.id || !selectedAI) return;
    setSwitching(true);
    try {
      await switchInstalledAIBinding(detail.record.id, selectedAI);
      message.success("绑定已更新，容器应用请重启后生效");
      onClose();
    } catch (err) {
      message.error(reportError(err, "更换绑定失败"));
    } finally {
      setSwitching(false);
    }
  };

  return (
    <Modal
      open={!!detail}
      title="安装记录详情"
      width={760}
      footer={null}
      onCancel={onClose}
      destroyOnHidden
    >
      {loading && <Spin style={{ display: "block", margin: "16px auto" }} />}
      {detail?.record && (
        <Descriptions column={2} size="small" bordered>
          <Descriptions.Item label="应用">
            {detail.record.app_name || detail.record.ident}
          </Descriptions.Item>
          <Descriptions.Item label="版本">
            {storeVersionText(detail.record.version) || "-"}
          </Descriptions.Item>
          <Descriptions.Item label="状态">
            {detail.record.status?.startsWith("installed") ? (
              <Tag color="green">已安装</Tag>
            ) : (
              <Tag color="red">异常</Tag>
            )}
          </Descriptions.Item>
          <Descriptions.Item label="安装时间">
            {detail.record.installed_at
              ? formatDateTime(detail.record.installed_at)
              : "-"}
          </Descriptions.Item>
          {detail.record.ai_account_uuid ? (
            <Descriptions.Item label="AI 平台账户" span={2}>
              <Space orientation="vertical" size={6} style={{ width: "100%" }}>
                <Space size={6} wrap>
                  <Tag color="blue">已绑定</Tag>
                  <Typography.Text className="ai-asset-mono">
                    {detail.record.ai_account_uuid}
                  </Typography.Text>
                  {detail.record.ai_model ? (
                    <Tag>{detail.record.ai_model}</Tag>
                  ) : null}
                </Space>
                <Space size={6} wrap>
                  <Select
                    size="small"
                    style={{ minWidth: 240 }}
                    placeholder="选择其他已验证账户"
                    value={selectedAI || undefined}
                    onChange={setSelectedAI}
                    options={aiAccounts.map((item) => ({
                      label: `${item.name} · ${item.platform_name} · ${item.model || "默认模型"}`,
                      value: item.uuid,
                    }))}
                  />
                  <Button
                    size="small"
                    type="primary"
                    loading={switching}
                    disabled={!selectedAI}
                    onClick={() => void handleSwitchAI()}
                  >
                    更换绑定
                  </Button>
                </Space>
              </Space>
            </Descriptions.Item>
          ) : null}
          <Descriptions.Item label="工作目录" span={2}>
            <Space size={8} wrap>
              <Typography.Text copyable={{ text: workDir }}>
                {workDir || "-"}
              </Typography.Text>
              {workDir ? (
                <Tooltip title="在文件管理中打开该目录">
                  <Button
                    size="small"
                    type="link"
                    icon={<FolderOpenOutlined />}
                    onClick={() => openWorkDirInFileManager(workDir)}
                  >
                    打开目录
                  </Button>
                </Tooltip>
              ) : null}
            </Space>
          </Descriptions.Item>
        </Descriptions>
      )}
      <div
        style={{
          marginTop: 16,
          marginBottom: 8,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        <h4 style={{ margin: 0 }}>
          {binary
            ? `systemd 单元（gopanel-${detail.record.ident}.service）`
            : "编排文件（compose.yaml）"}
        </h4>
        <Space size={4}>
          {binary && (
            <Button
              size="small"
              type="link"
              icon={<EditOutlined />}
              onClick={() => setEnvEditing(true)}
            >
              编辑环境变量（.env）
            </Button>
          )}
          {!detail?.missing && (
            <CopyButton
              size="small"
              label={binary ? "UNIT" : "YAML"}
              getText={() => detail?.compose || ""}
              disabled={!detail?.compose}
            />
          )}
        </Space>
      </div>
      {detail?.missing ? (
        <Alert
          type="warning"
          showIcon
          title={
            binary
              ? `未找到 systemd 单元文件（/etc/systemd/system/gopanel-${detail.record.ident}.service）`
              : "工作目录中未找到 compose.yaml"
          }
          description={
            <Space orientation="vertical" size={8}>
              <span>
                {binary
                  ? "服务可能已被移除。可在文件管理中打开工作目录核对应用文件，或重新走一次安装向导重建单元。"
                  : "可在文件管理中打开工作目录手工补一份，或重新走一次安装向导生成。"}
              </span>
              <Space size={8} wrap>
                <Button
                  size="small"
                  icon={<FolderOpenOutlined />}
                  onClick={() => openWorkDirInFileManager(workDir)}
                >
                  打开工作目录
                </Button>
                {stackURL ? (
                  <Button
                    size="small"
                    type="link"
                    icon={<ExportOutlined />}
                    href={stackURL}
                    target="_blank"
                    rel="noreferrer noopener"
                  >
                    查看仓库中的应用描述
                  </Button>
                ) : null}
              </Space>
            </Space>
          }
        />
      ) : (
        <pre
          style={{
            whiteSpace: "pre-wrap",
            // 代码预览区使用玻璃表面色，随主题明暗切换
            background: "var(--glass-bg-strong)",
            padding: 12,
            maxHeight: 360,
            overflow: "auto",
          }}
        >
          {detail?.compose || ""}
        </pre>
      )}
      {/* 二进制应用：编辑 .env 变量文件（保存后服务运行中自动重启生效） */}
      <EnvEditModal
        installedId={envEditing ? (detail?.record?.id ?? null) : null}
        onClose={() => setEnvEditing(false)}
      />
    </Modal>
  );
}
