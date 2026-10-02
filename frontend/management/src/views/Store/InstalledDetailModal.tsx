/** 已安装应用详情弹窗（自 InstalledPanel.tsx 拆分） */
import {
  Alert,
  Button,
  Descriptions,
  Modal,
  Popconfirm,
  Space,
  Spin,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import {
  DeleteOutlined,
  ExportOutlined,
  FolderOpenOutlined,
} from "@ant-design/icons";
import { useState } from "react";
import type {
  StoreInstalledDetail,
  StoreInstalledItem,
} from "@/types/store/response";
import { locateFile } from "@/api/file";
import { formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";
import { normalizeExternalURL } from "./storeLinks";

interface Props {
  detail: StoreInstalledDetail | null; /** 已安装应用详情（必填，null 表示未加载） */
  loading: boolean; /** 加载中状态（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
  onDelete?: (
    record: StoreInstalledItem,
  ) => void; /** 删除安装记录回调（可选） */
}

export default function InstalledDetailModal({
  detail,
  loading,
  onClose,
  onDelete,
}: Props) {
  const [locating, setLocating] = useState(false);
  const stackURL = normalizeExternalURL(detail?.repo_raw_url || "");
  /** 工作目录绝对路径优先，缺省退回相对路径（老记录未补字段时也能点） */
  const workDir = detail?.work_dir_abs || detail?.record?.work_dir || "";

  /**
   * 跳转文件管理并定位到该应用的工作目录（绝对路径交给后端换算）。
   *
   * 工作目录可能落在文件管理根目录之外（如面板数据目录与磁盘根不同），此时
   * 后端返回 400「越界」。这属于预期情况而非故障：改为给出可复制的绝对路径 +
   * 根目录说明，而不是只弹一句报错。
   */
  const openWorkDir = async () => {
    if (!workDir) {
      message.warning("该安装记录没有工作目录信息");
      return;
    }
    setLocating(true);
    try {
      const { path } = await locateFile(workDir);
      const query = path ? `?path=${encodeURIComponent(path)}` : "";
      window.open(
        `${import.meta.env.BASE_URL}#/manager/file${query}`,
        "_blank",
        "noopener",
      );
    } catch (e) {
      const detail = reportError(e, "跳转文件管理失败");
      message.warning(
        `该目录不在文件管理范围内，可在服务器上直接访问：${workDir}（${detail}）`,
        8,
      );
    } finally {
      setLocating(false);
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
            {detail.record.version ? `v${detail.record.version}` : "-"}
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
                    loading={locating}
                    onClick={openWorkDir}
                  >
                    打开目录
                  </Button>
                </Tooltip>
              ) : null}
            </Space>
          </Descriptions.Item>
        </Descriptions>
      )}
      <h4 style={{ marginTop: 16 }}>编排文件（compose.yaml）</h4>
      {detail?.missing ? (
        <Alert
          type="warning"
          showIcon
          message="工作目录中未找到 compose.yaml"
          description={
            <Space direction="vertical" size={8}>
              <span>
                可在文件管理中打开工作目录手工补一份，或重新走一次安装向导生成。
              </span>
              <Space size={8} wrap>
                <Button
                  size="small"
                  icon={<FolderOpenOutlined />}
                  loading={locating}
                  onClick={openWorkDir}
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
      {detail?.record && onDelete ? (
        <div style={{ marginTop: 16, textAlign: "right" }}>
          <Popconfirm
            title="仅删除安装记录，不影响已运行的容器"
            onConfirm={() => onDelete(detail.record)}
          >
            <Button danger icon={<DeleteOutlined />} size="small">
              删除安装记录
            </Button>
          </Popconfirm>
        </div>
      ) : null}
    </Modal>
  );
}
