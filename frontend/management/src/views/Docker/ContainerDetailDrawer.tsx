/** 容器详情抽屉：状态 / 配置 / 端口 / 挂载 / 网络 / 环境变量 */
import { Descriptions, Drawer, Empty, Space, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerContainerDetail,
  DockerContainerMount,
  DockerContainerNetwork,
  DockerContainerPort,
} from "@/types/docker/detail";
import { detailTime, stateColor } from "./detailShared";

const { Text } = Typography;

/** 端口映射表格列 */
const portColumns: ColumnsType<DockerContainerPort> = [
  {
    title: "宿主地址",
    dataIndex: "ip",
    render: (v: string) => v || "0.0.0.0",
  },
  {
    title: "宿主端口",
    dataIndex: "public_port",
    render: (v: number) => v || "未发布",
  },
  { title: "容器端口", dataIndex: "private_port" },
  { title: "协议", dataIndex: "type" },
];

/** 挂载表格列 */
const mountColumns: ColumnsType<DockerContainerMount> = [
  { title: "类型", dataIndex: "type", width: 80 },
  {
    title: "宿主来源",
    dataIndex: "source",
    ellipsis: true,
    render: (v: string) => <Text copyable={!!v}>{v || "-"}</Text>,
  },
  {
    title: "容器路径",
    dataIndex: "destination",
    ellipsis: true,
  },
  {
    title: "权限",
    dataIndex: "rw",
    width: 80,
    render: (v: boolean, r) => <Tag>{v ? "读写" : "只读"}{r.mode ? "" : ""}</Tag>,
  },
];

/** 网络端点表格列 */
const networkColumns: ColumnsType<DockerContainerNetwork> = [
  { title: "网络", dataIndex: "name" },
  { title: "IP 地址", dataIndex: "ip_address", render: (v: string) => v || "-" },
  { title: "网关", dataIndex: "gateway", render: (v: string) => v || "-" },
  { title: "MAC", dataIndex: "mac_address", render: (v: string) => v || "-" },
];

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: DockerContainerDetail | null; /** 容器详情数据（必填，null 表示未加载） */
  loading: boolean; /** 详情加载中状态（必填） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
}

export default function ContainerDetailDrawer({
  open,
  detail,
  loading,
  onClose,
}: Props) {
  return (
    <Drawer
      title={detail ? `容器详情 ${detail.name}` : "容器详情"}
      open={open}
      width={760}
      onClose={onClose}
      loading={loading}
    >
      {detail && (
        <Space direction="vertical" size={16} style={{ width: "100%" }}>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="名称" span={2}>
              {detail.name}
            </Descriptions.Item>
            <Descriptions.Item label="容器 ID" span={2}>
              <Text copyable>{detail.id}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="状态">
              <Tag color={stateColor(detail.state)}>{detail.state}</Tag>
            </Descriptions.Item>
            <Descriptions.Item label="重启次数">
              {detail.restart_count}
            </Descriptions.Item>
            <Descriptions.Item label="镜像" span={2}>
              <Text copyable>{detail.image || "-"}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="镜像 ID" span={2}>
              <Text copyable>{detail.image_id || "-"}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="创建时间">
              {detailTime(detail.created)}
            </Descriptions.Item>
            <Descriptions.Item label="启动时间">
              {detailTime(detail.started_at)}
            </Descriptions.Item>
            <Descriptions.Item label="结束时间">
              {detailTime(detail.finished_at)}
            </Descriptions.Item>
            <Descriptions.Item label="退出码">
              {detail.exit_code}
            </Descriptions.Item>
            <Descriptions.Item label="平台">
              {detail.platform || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="网络模式">
              {detail.network_mode || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="主机名">
              {detail.hostname || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="运行用户">
              {detail.user || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="工作目录">
              {detail.working_dir || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="重启策略">
              {detail.restart_policy || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="特权模式">
              {detail.privileged ? "是" : "否"}
            </Descriptions.Item>
            <Descriptions.Item label="入口点" span={2}>
              <Text code>{detail.entrypoint || "-"}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="启动命令" span={2}>
              <Text code>{detail.cmd || "-"}</Text>
            </Descriptions.Item>
          </Descriptions>

          <DetailTable
            title="端口映射"
            rows={detail.ports}
            columns={portColumns}
            rowKey={(r) => `${r.ip}:${r.public_port}-${r.private_port}/${r.type}`}
            empty="无端口映射"
          />
          <DetailTable
            title="挂载"
            rows={detail.mounts}
            columns={mountColumns}
            rowKey={(r) => `${r.source}-${r.destination}`}
            empty="无挂载"
          />
          <DetailTable
            title="网络"
            rows={detail.networks}
            columns={networkColumns}
            rowKey={(r) => r.network_id || r.name}
            empty="未加入任何网络"
          />

          <div>
            <h4>环境变量（{detail.env.length}）</h4>
            {detail.env.length === 0 ? (
              <Empty description="无环境变量" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              detail.env.map((item) => (
                <div key={item}>
                  <Text code>{item}</Text>
                </div>
              ))
            )}
          </div>
        </Space>
      )}
    </Drawer>
  );
}

/** 详情内嵌小表（统一空态与紧凑样式） */
function DetailTable<T extends object>(props: {
  title: string;
  rows: T[];
  columns: ColumnsType<T>;
  rowKey: (r: T) => string;
  empty: string;
}) {
  const { title, rows, columns, rowKey, empty } = props;
  return (
    <div>
      <h4>
        {title}（{rows.length}）
      </h4>
      <Table<T>
        rowKey={rowKey}
        size="small"
        pagination={false}
        dataSource={rows}
        columns={columns}
        locale={{ emptyText: empty }}
      />
    </div>
  );
}
