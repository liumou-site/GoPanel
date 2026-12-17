/** 容器详情内容：基础信息、规格、端口 / 挂载 / 网络、健康记录与环境变量 */
import { Descriptions, Empty, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerContainerDetail,
  DockerContainerHealthResult,
  DockerContainerMount,
  DockerContainerNetwork,
  DockerContainerPort,
} from "@/types/container/detail";
import type { DockerContainerStat } from "@/types/container/response";
import { formatBytes } from "@/utils/format";
import { DetailTable, detailTime, stateColor } from "./detailShared";

const { Text } = Typography;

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
    render: (v: boolean) => <Tag>{v ? "读写" : "只读"}</Tag>,
  },
];

const networkColumns: ColumnsType<DockerContainerNetwork> = [
  { title: "网络", dataIndex: "name" },
  {
    title: "IP 地址",
    dataIndex: "ip_address",
    render: (v: string) => v || "-",
  },
  { title: "网关", dataIndex: "gateway", render: (v: string) => v || "-" },
  { title: "MAC", dataIndex: "mac_address", render: (v: string) => v || "-" },
];

const healthColumns: ColumnsType<DockerContainerHealthResult> = [
  {
    title: "时间",
    dataIndex: "start",
    width: 180,
    render: (v: string) => detailTime(v),
  },
  {
    title: "结果",
    dataIndex: "exit_code",
    width: 80,
    render: (v: number) => (
      <Tag color={v === 0 ? "green" : "red"}>
        {v === 0 ? "健康" : `退出 ${v}`}
      </Tag>
    ),
  },
  {
    title: "输出",
    dataIndex: "output",
    render: (v: string) => (
      <Typography.Text
        ellipsis={{ tooltip: v }}
        style={{ maxWidth: 360, fontSize: 12 }}
      >
        {v || "-"}
      </Typography.Text>
    ),
  },
];

interface Props {
  detail: DockerContainerDetail;
  lxc: boolean;
  stat?: DockerContainerStat;
}

export default function ContainerDetailContent({ detail, lxc, stat }: Props) {
  const cpuSpec =
    detail.resources.cpu_cores > 0
      ? `${detail.resources.cpu_cores} 核`
      : "不限";
  const memorySpec =
    detail.resources.memory_bytes > 0
      ? formatBytes(detail.resources.memory_bytes)
      : "不限";
  const swapSpec =
    detail.resources.memory_swap_bytes > 0
      ? formatBytes(detail.resources.memory_swap_bytes)
      : "不限";

  return (
    <Descriptions column={2} size="small" bordered>
      <Descriptions.Item label="名称" span={2}>
        {detail.name}
      </Descriptions.Item>
      <Descriptions.Item label="容器 ID" span={2}>
        {detail.container_id ? `#${detail.container_id}` : "-"}
      </Descriptions.Item>
      <Descriptions.Item label="引擎标识" span={2}>
        <Text copyable>{detail.id}</Text>
      </Descriptions.Item>
      <Descriptions.Item label="状态">
        <Tag color={stateColor(detail.state)}>{detail.state}</Tag>
      </Descriptions.Item>
      {detail.health && detail.health.status !== "none" && (
        <Descriptions.Item label="健康检查">
          <Tag
            color={
              detail.health.status === "healthy"
                ? "green"
                : detail.health.status === "starting"
                  ? "gold"
                  : "red"
            }
          >
            {detail.health.status}
          </Tag>
          {detail.health.failing_streak > 0
            ? `（连续失败 ${detail.health.failing_streak} 次）`
            : ""}
        </Descriptions.Item>
      )}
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
        {detail.running ? "-" : detailTime(detail.finished_at)}
      </Descriptions.Item>
      <Descriptions.Item label="退出码">
        {detail.running ? "-" : detail.exit_code}
      </Descriptions.Item>
      <Descriptions.Item label="OOM 终止">
        {detail.oom_killed ? <Tag color="red">是</Tag> : "-"}
      </Descriptions.Item>
      {detail.error ? (
        <Descriptions.Item label="退出错误" span={2}>
          <Typography.Text type="danger">{detail.error}</Typography.Text>
        </Descriptions.Item>
      ) : null}
      <Descriptions.Item label="平台">
        {detail.platform || "-"}
      </Descriptions.Item>
      <Descriptions.Item label="网络模式">
        {detail.network_mode || "-"}
      </Descriptions.Item>
      {lxc && (
        <>
          <Descriptions.Item label="CPU 规格">{cpuSpec}</Descriptions.Item>
          <Descriptions.Item label="内存规格">{memorySpec}</Descriptions.Item>
          <Descriptions.Item label="Swap 规格">{swapSpec}</Descriptions.Item>
          <Descriptions.Item label="当前 CPU 使用率">
            {stat ? `${stat.cpu.toFixed(2)}%` : "-"}
          </Descriptions.Item>
          <Descriptions.Item label="当前内存使用">
            {stat
              ? `${formatBytes(stat.mem_usage)}（${stat.mem.toFixed(2)}%）`
              : "-"}
          </Descriptions.Item>
          <Descriptions.Item label="开机自启">
            <Tag color={detail.onboot ? "green" : "default"}>
              {detail.onboot ? "已开启" : "未开启"}
            </Tag>
          </Descriptions.Item>
          <Descriptions.Item label="启动顺序">
            {detail.onboot && detail.start_order > 0 ? detail.start_order : "-"}
          </Descriptions.Item>
          <Descriptions.Item label="磁盘路径" span={2}>
            <Text copyable={!!detail.disk_dir}>{detail.disk_dir || "-"}</Text>
          </Descriptions.Item>
        </>
      )}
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
  );
}

/** 端口 / 挂载 / 网络 / 健康检查记录 / 环境变量表格区块 */
export function ContainerDetailTables({
  detail,
  lxc,
}: {
  detail: DockerContainerDetail;
  lxc: boolean;
}) {
  return (
    <>
      {!lxc && (
        <>
          <DetailTable
            title="端口映射"
            rows={detail.ports}
            columns={portColumns}
            rowKey={(r) =>
              `${r.ip}:${r.public_port}-${r.private_port}/${r.type}`
            }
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
        </>
      )}

      {detail.health && detail.health.log.length > 0 && (
        <DetailTable
          title="健康检查记录"
          rows={detail.health.log.slice().reverse()}
          columns={healthColumns}
          rowKey={(r) => `${r.start}-${r.exit_code}`}
          empty="暂无健康检查记录"
        />
      )}

      <div>
        <h4>环境变量（{detail.env.length}）</h4>
        {detail.env.length === 0 ? (
          <Empty
            description="无环境变量"
            image={Empty.PRESENTED_IMAGE_SIMPLE}
          />
        ) : (
          detail.env.map((item) => (
            <div key={item}>
              <Text code>{item}</Text>
            </div>
          ))
        )}
      </div>
    </>
  );
}
