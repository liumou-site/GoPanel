/**
 * 离线安装标签页：上传「主应用包 + 专用配置文件（app.toml）」，后端校验通过后
 * 复用既有安装向导完成安装；下方列出已导入的离线应用（可重复安装 / 覆盖式升级）。
 *
 * 上传即校验：配置文件可解析、字段齐全、架构匹配、归档与类型一致，全部通过才会
 * 登记应用；校验不过时后端返回 400 与具体原因，不会留下半截记录。安装任务的
 * 「拉取镜像 / 下载归档」步骤按离线标记改为「加载本地归档 / 解压离线安装包」，
 * 全程无需访问外网（见后端 store_task_images.go / store_binary_task.go）。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Empty,
  Row,
  Space,
  Spin,
  Tag,
  Typography,
  Upload,
  message,
} from "antd";
import {
  CloudUploadOutlined,
  InboxOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { getStoreOfflineApps, uploadStoreOfflinePackage } from "@/api/store";
import type {
  StoreAppItem,
  StoreOfflineUploadResult,
} from "@/types/store/response";
import { reportError } from "@/utils/error";
import AppCard from "./AppCard";
import "./store.css";

interface OfflinePanelProps {
  /** 打开应用安装向导（复用既有两步向导，入口为已登记的应用记录） */
  onOpenApp: (app: StoreAppItem) => void;
  /** 父级刷新信号（安装完成后自增），变化时重载已导入列表 */
  refreshKey: number;
}

/** 部署类型标签（与向导 / 市场筛选口径一致） */
const OFFLINE_TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
};

export default function OfflinePanel({
  onOpenApp,
  refreshKey,
}: OfflinePanelProps) {
  const [configFile, setConfigFile] = useState<File | null>(null);
  const [archiveFile, setArchiveFile] = useState<File | null>(null);
  const [uploading, setUploading] = useState(false);
  const [result, setResult] = useState<StoreOfflineUploadResult | null>(null);
  const [apps, setApps] = useState<StoreAppItem[]>([]);
  const [loading, setLoading] = useState(false);

  const loadApps = useCallback(async () => {
    setLoading(true);
    try {
      setApps(await getStoreOfflineApps());
    } catch (err) {
      message.error(reportError(err, "加载离线应用失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadApps();
    // 首屏加载一次；refreshKey 变化（安装完成 / 手动刷新）时重载
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey]);

  /** 上传校验通过后登记的应用记录（用于直接进入安装向导） */
  const registered = apps.find((app) => app.id === result?.id) || null;

  const resetPicked = () => {
    setConfigFile(null);
    setArchiveFile(null);
    setResult(null);
  };

  const doUpload = async () => {
    if (!configFile || !archiveFile) {
      message.warning("请先选择专用配置文件（app.toml）与主应用包");
      return;
    }
    setUploading(true);
    try {
      const res = await uploadStoreOfflinePackage(configFile, archiveFile);
      setResult(res);
      message.success(`离线安装包校验通过：${res.name} v${res.version}`);
      resetPicked();
      await loadApps();
    } catch (err) {
      // 校验失败后端返回 400 与具体原因，不会登记任何应用记录
      message.error(reportError(err, "上传离线安装包失败"));
    } finally {
      setUploading(false);
    }
  };

  /** 上传区：config 与 archive 两个选择框（不自动上传，点「校验并登记」统一提交） */
  const uploadZone = (
    <Card
      title={
        <Space size={8}>
          <CloudUploadOutlined />
          上传离线安装包
        </Space>
      }
    >
      <Space direction="vertical" size={16} style={{ width: "100%" }}>
        <Alert
          type="info"
          showIcon
          message="离线安装包由「主应用包 + 专用配置文件」两个文件组成"
          description={
            <Typography.Paragraph style={{ marginBottom: 0 }}>
              主应用包：docker 应用为 <Typography.Text code>docker save</Typography.Text>{" "}
              导出的镜像归档（.tar / .tar.gz）；二进制应用为可分发压缩包
              （.tar.gz / .tgz）。专用配置文件为与商店应用描述同规范的
              <Typography.Text code>app.toml</Typography.Text>
              （顶层声明 ident、name、version、type 与应用内容，docker 提供
              compose 模板，binary 提供 [binary] 段）。上传后先做数据有效性校验，
              通过后进入既有安装向导；安装时镜像从本地归档加载（binary 直接解压
              压缩包），全程无需访问外网。
            </Typography.Paragraph>
          }
        />
        <Row gutter={16}>
          <Col span={12}>
            <Upload.Dragger
              accept=".toml"
              maxCount={1}
              multiple={false}
              disabled={uploading}
              beforeUpload={(f) => {
                setConfigFile(f as File);
                setResult(null);
                return false;
              }}
              onRemove={() => setConfigFile(null)}
              fileList={
                configFile ? [{ uid: "-1", name: configFile.name }] : []
              }
            >
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">专用配置文件 app.toml</p>
              <p className="ant-upload-hint">
                与商店应用描述同规范（≤ 1 MiB）
              </p>
            </Upload.Dragger>
          </Col>
          <Col span={12}>
            <Upload.Dragger
              accept=".tar,.tar.gz,.tgz,.gz"
              maxCount={1}
              multiple={false}
              disabled={uploading}
              beforeUpload={(f) => {
                setArchiveFile(f as File);
                setResult(null);
                return false;
              }}
              onRemove={() => setArchiveFile(null)}
              fileList={
                archiveFile ? [{ uid: "-1", name: archiveFile.name }] : []
              }
            >
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">主应用包</p>
              <p className="ant-upload-hint">
                docker 镜像归档 tar / 二进制 .tar.gz（≤ 2 GiB）
              </p>
            </Upload.Dragger>
          </Col>
        </Row>
        <Space>
          <Button
            type="primary"
            loading={uploading}
            disabled={!configFile || !archiveFile}
            onClick={doUpload}
          >
            校验并登记
          </Button>
          <Button disabled={uploading} onClick={resetPicked}>
            清空重选
          </Button>
        </Space>
      </Space>
    </Card>
  );

  /** 校验结果卡：展示登记信息与警告，可直接进入安装向导 */
  const resultZone = result ? (
    <Card title={`校验通过：${result.name}`} style={{ marginTop: 16 }}>
      <Descriptions
        size="small"
        column={2}
        items={[
          { key: "name", label: "应用名", children: result.name },
          { key: "ident", label: "标识", children: result.ident },
          {
            key: "type",
            label: "部署类型",
            children: (
              <Tag color={result.type === "binary" ? "purple" : "blue"}>
                {OFFLINE_TYPE_LABELS[result.type] || result.type}
              </Tag>
            ),
          },
          {
            key: "version",
            label: "版本",
            children: `v${result.version}`,
          },
          { key: "category", label: "分类", children: result.category || "其他" },
          {
            key: "arch",
            label: "支持架构",
            children:
              result.arch && result.arch.length > 0
                ? result.arch.join(" / ")
                : "不限",
          },
          {
            key: "archive",
            label: "主应用包",
            children: result.archive,
          },
        ]}
      />
      {result.images && result.images.length > 0 ? (
        <Typography.Paragraph style={{ marginBottom: 8, fontSize: 12 }}>
          <Typography.Text strong>归档内含镜像：</Typography.Text>
          {result.images.map((img) => (
            <Tag key={img} style={{ marginTop: 4 }}>
              {img}
            </Tag>
          ))}
        </Typography.Paragraph>
      ) : null}
      {result.warnings && result.warnings.length > 0 ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: 8 }}
          message="注意事项"
          description={result.warnings.map((w) => (
            <div key={w}>· {w}</div>
          ))}
        />
      ) : null}
      <Space style={{ marginTop: 16 }}>
        <Button
          type="primary"
          disabled={!registered}
          onClick={() => registered && onOpenApp(registered)}
        >
          进入安装向导
        </Button>
        <Button onClick={() => setResult(null)}>继续上传其他应用</Button>
      </Space>
    </Card>
  ) : null;

  /** 已导入列表：复用市场卡片，点击进入安装向导（可重复安装 / 覆盖式升级） */
  const appsZone = (
    <Card
      title={`已导入的离线应用（${apps.length}）`}
      style={{ marginTop: 16 }}
      extra={
        <Button
          size="small"
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={loadApps}
        >
          刷新
        </Button>
      }
    >
      {loading ? (
        <Spin />
      ) : apps.length === 0 ? (
        <Empty description="暂无导入的离线应用，请先在上方上传安装包" />
      ) : (
        <div className="store-app-grid">
          {apps.map((app) => (
            <AppCard
              key={`${app.repo_key}-${app.ident}`}
              app={app}
              onDetail={onOpenApp}
              onInstall={onOpenApp}
            />
          ))}
        </div>
      )}
    </Card>
  );

  return (
    <Space direction="vertical" size={0} style={{ width: "100%" }}>
      {uploadZone}
      {resultZone}
      {appsZone}
    </Space>
  );
}