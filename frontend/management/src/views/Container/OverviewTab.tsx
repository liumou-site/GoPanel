/** Docker 概览 Tab：容器状态分布 + 资源计数 + 磁盘占用 */
import {
  Alert,
  App,
  Button,
  Card,
  Col,
  Row,
  Space,
  Spin,
  Statistic,
  Table,
  Typography,
} from "antd";
import { ClearOutlined, ReloadOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import { useState } from "react";
import { pruneDockerBuildCache } from "@/api/container";
import { useDockerInfo } from "@/hooks/useContainer";
import { reportError } from "@/utils/error";
import ContainerEventsPanel from "./ContainerEventsPanel";
import TaskProgressModal from "./TaskProgressModal";

/** 磁盘占用表格行 */
type DiskRow = {
  key: string;
  label: string;
  size: number;
};

function formatSize(bytes: number): string {
  if (!bytes) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = bytes;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v < 10 && i > 0 ? 1 : 0)} ${units[i]}`;
}

function formatTime(ms?: number): string {
  if (!ms) return "采集时间未知";
  return new Date(ms).toLocaleTimeString("zh-CN", { hour12: false });
}

export default function OverviewTab({ engine }: { engine?: string }) {
  const { info, loading, error, refresh } = useDockerInfo();
  const { modal, message } = App.useApp();
  const [pruning, setPruning] = useState(false);
  const [pruneTaskId, setPruneTaskId] = useState<string | null>(null);

  /** 清理未使用的构建缓存：创建后台任务（缓存大时可达分钟级），弹窗跟踪进度，完成后刷新概览 */
  const pruneBuildCache = () => {
    modal.confirm({
      title: "清理构建缓存？",
      content:
        "将删除未被构建使用的缓存记录，正在被构建引用的缓存会保留。" +
        "清理后下一次构建可能需要重新编译，耗时会变长。",
      okText: "清理",
      okButtonProps: { danger: true },
      cancelText: "取消",
      onOk: async () => {
        setPruning(true);
        try {
          const { task_id } = await pruneDockerBuildCache();
          setPruneTaskId(task_id);
          return true;
        } catch (err) {
          message.error(reportError(err, "清理构建缓存失败"));
          return false;
        } finally {
          setPruning(false);
        }
      },
    });
  };

  // 请求失败且无任何数据时给出明确错误态，不再静默渲染误导性的全 0
  if (error && !info) {
    return (
      <Alert
        type="error"
        showIcon
        title="容器引擎概览数据加载失败"
        description={
          error ||
          "无法从容器引擎获取概览数据，请确认容器引擎服务正在运行后重试。"
        }
        action={
          <Button size="small" icon={<ReloadOutlined />} onClick={refresh}>
            重试
          </Button>
        }
      />
    );
  }

  const containerCards = [
    { label: "所有容器", value: info?.containers_total ?? 0, color: "default" },
    { label: "运行中", value: info?.containers_running ?? 0, color: "green" },
    { label: "已停止", value: info?.containers_stopped ?? 0, color: "default" },
    { label: "已暂停", value: info?.containers_paused ?? 0, color: "orange" },
  ];

  const resourceCards = [
    { title: "镜像", value: info?.images ?? 0 },
    { title: "网络", value: info?.networks ?? 0 },
    { title: "数据卷", value: info?.volumes ?? 0 },
  ];

  // 磁盘占用统一按**共享去重**后的口径给：镜像层在本地内容库里只存一份，
  // 多个镜像共用同一批层也只算一次 —— 逐项相加才是「磁盘被占了多少」。
  // layers_size（Σ各镜像累计大小）只作旁证：共享层多时会明显偏大（ISSUE #140）。
  const diskRows: DiskRow[] = [
    {
      key: "images",
      label: "镜像层（共享去重）",
      size: info?.images_size ?? 0,
    },
    {
      key: "containers",
      label: "容器可写层",
      size: info?.containers_size ?? 0,
    },
    { key: "volumes", label: "本地存储卷", size: info?.volumes_size ?? 0 },
    { key: "build", label: "构建缓存", size: info?.build_cache_size ?? 0 },
  ];

  const diskColumns: ColumnsType<DiskRow> = [
    { title: "类型", dataIndex: "label", key: "label" },
    {
      title: "已占用",
      dataIndex: "size",
      key: "size",
      render: (v: number) => formatSize(v),
    },
    {
      title: "操作",
      key: "action",
      width: 96,
      render: (_: unknown, row: DiskRow) =>
        row.key === "build" ? (
          <Button
            size="small"
            type="link"
            danger
            icon={<ClearOutlined />}
            disabled={!info?.build_cache_size || pruning}
            loading={pruning}
            onClick={pruneBuildCache}
          >
            清理
          </Button>
        ) : null,
    },
  ];

  return (
    <Spin spinning={loading}>
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        {/* 容器状态卡片 */}
        <Card size="small" title="容器">
          <Row gutter={16}>
            {containerCards.map((c) => (
              <Col span={6} key={c.label}>
                <Statistic
                  title={c.label}
                  value={c.value}
                  styles={{
                    content: {
                      color: c.color === "green" ? "#52c41a" : undefined,
                    },
                  }}
                />
              </Col>
            ))}
          </Row>
        </Card>

        {/* 资源计数 */}
        <Row gutter={16}>
          {resourceCards.map((r) => (
            <Col span={8} key={r.title}>
              <Card size="small">
                <Statistic title={r.title} value={r.value} />
              </Card>
            </Col>
          ))}
        </Row>

        {/* 磁盘占用：镜像是分层存储，同一层只存一份；逐项相加即真实占用 */}
        <Card
          size="small"
          title="磁盘占用"
          extra={
            <Space size={12}>
              {info?.layers_size
                ? `镜像各层累计 ${formatSize(info.layers_size)}（含共享层，非占用）`
                : undefined}
              <Typography.Text type="secondary">
                更新于 {formatTime(info?.collected_at)}
              </Typography.Text>
              <Button
                size="small"
                type="text"
                icon={<ReloadOutlined />}
                loading={loading}
                onClick={refresh}
              >
                刷新
              </Button>
            </Space>
          }
        >
          <Table
            size="small"
            pagination={false}
            dataSource={diskRows}
            rowKey="key"
            columns={diskColumns}
          />
        </Card>

        {/* 引擎信息 */}
        <Card size="small" title="引擎信息">
          <Row gutter={16}>
            <Col span={6}>
              <Statistic title="版本" value={info?.version || "-"} />
            </Col>
            <Col span={6}>
              <Statistic title="存储驱动" value={info?.storage_driver || "-"} />
            </Col>
            <Col span={6}>
              <Statistic
                title="Cgroup Driver"
                value={info?.cgroup_driver || "-"}
              />
            </Col>
            <Col span={6}>
              <Statistic
                title="数据根目录"
                value={info?.docker_root_dir || "-"}
              />
            </Col>
          </Row>
        </Card>

        <ContainerEventsPanel engine={engine} />
      </Space>
      <TaskProgressModal
        taskId={pruneTaskId}
        title="清理构建缓存"
        onClose={() => setPruneTaskId(null)}
        onTerminal={(task) => {
          if (task.status === "success") {
            message.success(task.result || "构建缓存清理完成");
          }
          void refresh();
        }}
      />
    </Spin>
  );
}
