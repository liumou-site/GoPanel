/**
 * 已安装应用导出弹窗：把已安装应用导出为「离线安装包」（主应用包 + 专用配置文件），
 * 拿到另一台机器的应用商店「离线安装」导入，全程无需访问外网。
 *
 * - 打开即拉取导出预览：架构限定（仅当前宿主机架构，导出包不可跨架构安装）、
 *   docker 应用将打包的镜像清单、两份文件的规范文件名与不可导出原因；
 * - 两份文件分两次下载：配置文件（小）即时生成；主应用包（docker 需在服务器上
 *   执行 docker save 并压缩，可能耗时数分钟）由后端打包完成后开始下载；
 * - 导出对话与导出文件名同源（均来自预览），不会出现「对话说的」与「下到的」不一致。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Descriptions,
  Modal,
  Space,
  Spin,
  Tag,
  Typography,
  message,
} from "antd";
import { DownloadOutlined, ExportOutlined } from "@ant-design/icons";
import {
  downloadStoreExportArchive,
  downloadStoreExportConfig,
  getStoreExportPreview,
} from "@/api/storeInstalled";
import type {
  StoreExportPreview,
  StoreInstalledItem,
} from "@/types/store/response";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";

interface Props {
  /** 导出的安装记录（null = 弹窗关闭） */
  record: StoreInstalledItem | null;
  onClose: () => void;
}

const TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
};

export default function InstalledExportModal({ record, onClose }: Props) {
  const [preview, setPreview] = useState<StoreExportPreview | null>(null);
  const [loading, setLoading] = useState(false);
  const [downloadingConfig, setDownloadingConfig] = useState(false);
  const [downloadingArchive, setDownloadingArchive] = useState(false);
  const open = !!record;

  const load = useCallback(async (id: number) => {
    setLoading(true);
    try {
      setPreview(await getStoreExportPreview(id));
    } catch (err) {
      message.error(reportError(err, "读取导出预览失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (record) {
      setPreview(null);
      void load(record.id);
    }
  }, [record, load]);

  const blocked = !!preview && (preview.problems?.length ?? 0) > 0;

  /** 下载配置文件：服务端按应用描述现生成（架构仅本机 + 镜像参数固化） */
  const doDownloadConfig = async () => {
    if (!record) return;
    setDownloadingConfig(true);
    try {
      const blob = await downloadStoreExportConfig(record.id);
      downloadBlob(blob, preview?.config_name || "app.toml");
      message.success("专用配置文件已开始下载");
    } catch (err) {
      message.error(reportError(err, "下载配置文件失败"));
    } finally {
      setDownloadingConfig(false);
    }
  };

  /** 下载主应用包：docker 需在服务器上打包镜像，可能耗时数分钟（按钮持续 loading） */
  const doDownloadArchive = async () => {
    if (!record) return;
    setDownloadingArchive(true);
    try {
      const blob = await downloadStoreExportArchive(record.id);
      downloadBlob(blob, preview?.archive_name || "app.tar.gz");
      message.success("主应用包已开始下载");
    } catch (err) {
      message.error(reportError(err, "下载主应用包失败"));
    } finally {
      setDownloadingArchive(false);
    }
  };

  const close = () => {
    if (downloadingConfig || downloadingArchive) {
      return;
    }
    onClose();
  };

  return (
    <Modal
      title={
        <Space size={8}>
          <ExportOutlined />
          导出离线安装包{record ? ` — ${record.app_name || record.ident}` : ""}
        </Space>
      }
      open={open}
      onCancel={close}
      footer={
        preview && !blocked ? (
          <Space>
            <Button
              icon={<DownloadOutlined />}
              loading={downloadingConfig}
              onClick={doDownloadConfig}
            >
              下载配置文件（{preview.config_name}）
            </Button>
            <Button
              type="primary"
              icon={<DownloadOutlined />}
              loading={downloadingArchive}
              onClick={doDownloadArchive}
            >
              下载主应用包（{preview.archive_name}）
            </Button>
          </Space>
        ) : (
          <Button onClick={close}>关闭</Button>
        )
      }
      width={680}
      destroyOnHidden
    >
      {loading || !preview ? (
        <div style={{ textAlign: "center", padding: "32px 0" }}>
          <Spin />
          <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
            正在核对导出条件…
          </Typography.Paragraph>
        </div>
      ) : (
        <Space direction="vertical" size={12} style={{ width: "100%" }}>
          <Alert
            type="warning"
            showIcon
            message={`导出包仅支持当前宿主机架构：${preview.arch}`}
            description="导出的应用描述把支持架构限定为当前宿主机架构（GOARCH），在其他架构的机器上导入安装会被拒绝。如需跨架构分发，请改用应用官方发布的多架构产物。"
          />
          <Descriptions
            size="small"
            column={2}
            items={[
              { key: "name", label: "应用", children: preview.name },
              { key: "ident", label: "标识", children: preview.ident },
              {
                key: "type",
                label: "部署类型",
                children: (
                  <Tag color={preview.type === "binary" ? "purple" : "blue"}>
                    {TYPE_LABELS[preview.type] || preview.type}
                  </Tag>
                ),
              },
              {
                key: "version",
                label: "导出版本",
                children: `v${preview.version}`,
              },
            ]}
          />
          {preview.type === "docker" ? (
            <Typography.Paragraph style={{ marginBottom: 0, fontSize: 12 }}>
              <Typography.Text strong>
                将打包的镜像（本机实际运行的）：
              </Typography.Text>
              <div style={{ marginTop: 4 }}>
                {(preview.images || []).map((img) => (
                  <Tag key={img}>{img}</Tag>
                ))}
              </div>
            </Typography.Paragraph>
          ) : null}
          {preview.offline ? (
            <Alert
              type="info"
              showIcon
              message="该应用为离线导入：主应用包直接复用导入时的原始安装包"
            />
          ) : null}
          {blocked ? (
            <Alert
              type="error"
              showIcon
              message="当前无法导出"
              description={(preview.problems || []).map((p) => (
                <div key={p}>· {p}</div>
              ))}
            />
          ) : (
            <>
              <Alert
                type="info"
                showIcon
                message="导出包由两份文件组成，请在下方分别下载"
                description={
                  <>
                    ① 专用配置文件（{preview.config_name}
                    ）：由应用描述现生成，架构仅保留
                    {preview.arch}；② 主应用包（{preview.archive_name}）：
                    {preview.type === "docker"
                      ? "docker save 打包本机镜像（大镜像打包可能耗时数分钟，请耐心等待）"
                      : "应用工作目录重新打包（已排除 .env 变量文件）"}
                    。两份文件一起拿到目标机器「应用商店 →
                    离线安装」上传即可完成迁移。
                  </>
                }
              />
              {(preview.warnings?.length ?? 0) > 0 ? (
                <Alert
                  type="warning"
                  showIcon
                  message="注意事项"
                  description={preview.warnings?.map((w) => (
                    <div key={w}>· {w}</div>
                  ))}
                />
              ) : null}
            </>
          )}
        </Space>
      )}
    </Modal>
  );
}
