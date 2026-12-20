/**
 * 已安装应用导出弹窗：把已安装应用导出为**单文件**离线安装组合包
 * （gzip 压缩 tar，内含专用配置 app.toml 与主应用包），拿到另一台机器的
 * 应用商店「离线安装」上传这一个文件即可完成迁移，全程无需访问外网。
 *
 * - 打开即拉取导出预览：架构限定（仅当前宿主机架构，导出包不可跨架构安装）、
 *   docker 应用将打包的镜像清单、组合包规范文件名与不可导出原因；
 * - 单次下载：组合包由后端打包完成后开始下载（docker 需在服务器上执行
 *   docker save 并压缩，可能耗时数分钟）；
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
  createExportPackageTask,
  getStoreExportPreview,
} from "@/api/storeInstalled";
import { downloadTaskArtifact } from "@/api/task";
import { waitTaskTerminal } from "@/utils/taskFollow";
import type {
  StoreExportPreview,
  StoreInstalledItem,
} from "@/types/store/response";
import { storeVersionText } from "@/utils/storeChannel";
import { reportError, taskFailureMessage } from "@/utils/error";

interface Props {
  /** 导出的安装记录（null = 弹窗关闭） */
  record: StoreInstalledItem | null;
  onClose: () => void;
}

const TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
  package: "原生安装包",
};

export default function InstalledExportModal({ record, onClose }: Props) {
  const [preview, setPreview] = useState<StoreExportPreview | null>(null);
  const [loading, setLoading] = useState(false);
  const [downloading, setDownloading] = useState(false);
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

  /**
   * 下载组合包：创建后台打包任务（docker 需在服务器上 docker save，
   * 可能耗时数分钟），等待任务成功后凭票据自动下载产物。
   * 等待期间按钮持续 loading；中途关闭弹窗不影响任务，可稍后在任务中心下载。
   */
  const doDownload = async () => {
    if (!record) return;
    setDownloading(true);
    try {
      const { task_id } = await createExportPackageTask(record.id);
      const task = await waitTaskTerminal(task_id);
      if (task.status !== "success") {
        message.error(
          reportError(
            new Error(taskFailureMessage(task)),
            "导出离线安装组合包失败",
          ),
        );
        return;
      }
      await downloadTaskArtifact(task.id);
      message.success("离线安装组合包已开始下载");
    } catch (err) {
      message.error(reportError(err, "导出离线安装组合包失败"));
    } finally {
      setDownloading(false);
    }
  };

  const close = () => {
    if (downloading) {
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
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            loading={downloading}
            onClick={doDownload}
          >
            下载离线安装包（{preview.package_name}）
          </Button>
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
        <Space orientation="vertical" size={12} style={{ width: "100%" }}>
          <Alert
            type="warning"
            showIcon
            title={`导出包仅支持当前宿主机架构：${preview.arch}`}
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
                  <Tag
                    color={
                      preview.type === "binary"
                        ? "purple"
                        : preview.type === "package"
                          ? "gold"
                          : "blue"
                    }
                  >
                    {TYPE_LABELS[preview.type] || preview.type}
                  </Tag>
                ),
              },
              {
                key: "version",
                label: "导出版本",
                children: storeVersionText(preview.version),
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
              title="该应用为离线导入：主应用包直接复用导入时的原始安装包"
            />
          ) : null}
          {blocked ? (
            <Alert
              type="error"
              showIcon
              title="当前无法导出"
              description={(preview.problems || []).map((p) => (
                <div key={p}>· {p}</div>
              ))}
            />
          ) : (
            <>
              <Alert
                type="info"
                showIcon
                title="导出为单个压缩包（内含专用配置与主应用包）"
                description={
                  <>
                    下载的 {preview.package_name} 为 gzip
                    压缩包：内含①专用配置文件（{preview.config_name}
                    ，由应用描述现生成，架构仅保留
                    {preview.arch}）；②主应用包（{preview.archive_name}
                    ）：
                    {preview.type === "docker"
                      ? "docker save 打包本机镜像（大镜像打包可能耗时数分钟，请耐心等待）"
                      : "应用工作目录重新打包（已排除 .env 变量文件）"}
                    。这一个文件拿到目标机器「应用商店 →
                    离线安装」上传即可完成迁移。
                  </>
                }
              />
              {(preview.warnings?.length ?? 0) > 0 ? (
                <Alert
                  type="warning"
                  showIcon
                  title="注意事项"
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
