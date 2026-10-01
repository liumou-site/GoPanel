/** Docker 概览 Tab：容器状态分布 + 资源计数 + 磁盘占用 */
import { Card, Col, Row, Space, Statistic, Table } from "antd";
import { useDockerInfo } from "@/hooks/useDocker";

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

export default function OverviewTab() {
  const info = useDockerInfo();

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

  const diskRows = [
    { key: "images", label: "镜像", size: info?.images_size ?? 0 },
    { key: "containers", label: "容器", size: info?.containers_size ?? 0 },
    { key: "volumes", label: "本地存储卷", size: info?.volumes_size ?? 0 },
    { key: "build", label: "构建缓存", size: info?.build_cache_size ?? 0 },
  ];

  return (
    <Space direction="vertical" size={16} style={{ width: "100%" }}>
      {/* 容器状态卡片 */}
      <Card size="small" title="容器">
        <Row gutter={16}>
          {containerCards.map((c) => (
            <Col span={6} key={c.label}>
              <Statistic
                title={c.label}
                value={c.value}
                valueStyle={{
                  color: c.color === "green" ? "#52c41a" : undefined,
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

      {/* 磁盘占用 */}
      <Card size="small" title="磁盘占用">
        <Table
          size="small"
          pagination={false}
          dataSource={diskRows}
          rowKey="key"
          columns={[
            { title: "类型", dataIndex: "label", key: "label" },
            {
              title: "已占用",
              dataIndex: "size",
              key: "size",
              render: (v: number) => formatSize(v),
            },
          ]}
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
    </Space>
  );
}
