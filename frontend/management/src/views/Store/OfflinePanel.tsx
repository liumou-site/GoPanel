/**
 * 离线安装标签页：上传「主应用包 + 专用配置文件（app.toml）」完成登记后
 * 复用既有安装向导安装（上传卡见 OfflineUploadCard）；下方列出已导入的
 * 离线应用，可重复安装 / 覆盖式升级，未安装的可删除（记录与归档一并清理）。
 *
 * 安装任务的「拉取镜像 / 下载归档」步骤按离线标记改为「加载本地归档 /
 * 解压离线安装包」，全程无需访问外网（见后端 store_task_images.go /
 * store_binary_task.go）。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Empty,
  Popconfirm,
  Space,
  Spin,
  Tag,
  Typography,
  message,
} from "antd";
import { DeleteOutlined, ReloadOutlined } from "@ant-design/icons";
import { deleteStoreOfflineApp, getStoreOfflineApps } from "@/api/store";
import type {
  StoreAppItem,
  StoreOfflineUploadResult,
} from "@/types/store/response";
import { reportError } from "@/utils/error";
import { storeVersionText } from "@/utils/storeChannel";
import AppCard from "./AppCard";
import OfflineUploadCard, { OFFLINE_TYPE_LABELS } from "./OfflineUploadCard";
import "./store.css";

interface OfflinePanelProps {
  /** 打开应用安装向导（复用既有两步向导，入口为已登记的应用记录） */
  onOpenApp: (app: StoreAppItem) => void;
  /** 父级刷新信号（安装完成后自增），变化时重载已导入列表 */
  refreshKey: number;
}

export default function OfflinePanel({
  onOpenApp,
  refreshKey,
}: OfflinePanelProps) {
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

  /** 上传校验通过（登记完成）：刷新列表，结果卡可直达安装向导 */
  const handleRegistered = async (res: StoreOfflineUploadResult) => {
    setResult(res);
    await loadApps();
  };

  /** 删除离线导入的应用（未安装时才允许；后端同时清理归档目录） */
  const doDelete = async (app: StoreAppItem) => {
    try {
      await deleteStoreOfflineApp(app.id);
      message.success(`已删除离线应用 ${app.name}`);
      await loadApps();
    } catch (err) {
      message.error(reportError(err, "删除离线应用失败"));
    }
  };

  /** 校验结果卡：展示登记信息与警告，可直接进入安装向导 */
  const registered = apps.find((app) => app.id === result?.id) || null;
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
              <Tag
                color={
                  result.type === "binary"
                    ? "purple"
                    : result.type === "package"
                      ? "gold"
                      : "blue"
                }
              >
                {OFFLINE_TYPE_LABELS[result.type] || result.type}
              </Tag>
            ),
          },
          {
            key: "version",
            label: "版本",
            children: storeVersionText(result.version),
          },
          {
            key: "category",
            label: "分类",
            children: result.category || "其他",
          },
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
          title="注意事项"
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
              extraAction={
                app.installed ? null : (
                  <Popconfirm
                    title="删除该离线应用？"
                    description="将同时删除已上传的离线安装包（应用记录与归档目录），不影响已安装的其他应用。"
                    okText="删除"
                    cancelText="取消"
                    okButtonProps={{ danger: true }}
                    onConfirm={() => doDelete(app)}
                  >
                    <Button type="link" danger icon={<DeleteOutlined />}>
                      删除
                    </Button>
                  </Popconfirm>
                )
              }
            />
          ))}
        </div>
      )}
    </Card>
  );

  return (
    <Space orientation="vertical" size={0} style={{ width: "100%" }}>
      <OfflineUploadCard onRegistered={handleRegistered} />
      {resultZone}
      {appsZone}
    </Space>
  );
}
