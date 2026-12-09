/** 网络详情抽屉：标识 / 开关 / IPAM 子网 / 驱动选项 / 已连接容器 */
import {
  Button,
  Descriptions,
  Drawer,
  Popconfirm,
  Space,
  Tag,
  Typography,
} from "antd";
import { EditOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerNetworkContainer,
  DockerNetworkDetail,
  DockerNetworkSubnet,
  DockerNetworkSubnetStatus,
} from "@/types/container/detail";
import { DetailTable, StringList, detailTime } from "./detailShared";

const { Text } = Typography;

/** 子网配置表格列 */
const subnetColumns: ColumnsType<DockerNetworkSubnet> = [
  { title: "子网", dataIndex: "subnet" },
  { title: "地址范围", dataIndex: "ip_range", render: (v: string) => v || "-" },
  { title: "网关", dataIndex: "gateway", render: (v: string) => v || "-" },
];

/** 子网地址分配状态表格列 */
const subnetStatColumns: ColumnsType<DockerNetworkSubnetStatus> = [
  { title: "子网", dataIndex: "subnet" },
  { title: "已占用", dataIndex: "ips_in_use", width: 100 },
  { title: "剩余可分配", dataIndex: "dynamic_ips_available", width: 120 },
];

/** 容器端点表格列（末列按需提供「断开」操作） */
function containerColumns(
  onDisconnect?: (c: DockerNetworkContainer) => void,
): ColumnsType<DockerNetworkContainer> {
  const cols: ColumnsType<DockerNetworkContainer> = [
    { title: "容器名", dataIndex: "name", render: (v: string) => v || "-" },
    {
      title: "IPv4",
      dataIndex: "ipv4_address",
      render: (v: string) => v || "-",
    },
    {
      title: "IPv6",
      dataIndex: "ipv6_address",
      render: (v: string) => v || "-",
    },
    { title: "MAC", dataIndex: "mac_address", render: (v: string) => v || "-" },
  ];
  if (onDisconnect) {
    cols.push({
      title: "操作",
      key: "action",
      width: 90,
      render: (_, r) => (
        <Popconfirm
          title={`断开容器 ${r.name}？`}
          okText="断开"
          cancelText="取消"
          okButtonProps={{ danger: true }}
          onConfirm={() => onDisconnect(r)}
        >
          <Button type="link" size="small" danger>
            断开
          </Button>
        </Popconfirm>
      ),
    });
  }
  return cols;
}

/** 开启态的开关项（关闭态不展示，避免噪声） */
const switchTags = (d: DockerNetworkDetail): string[] => {
  const on: [boolean, string][] = [
    [d.ipv4, "IPv4"],
    [d.ipv6, "IPv6"],
    [d.internal, "内部网络"],
    [d.attachable, "可手动接入"],
    [d.ingress, "Ingress"],
    [d.config_only, "仅配置"],
  ];
  return on.filter(([enabled]) => enabled).map(([, name]) => name);
};

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: DockerNetworkDetail | null; /** 网络详情数据（必填，null 表示未加载） */
  loading: boolean; /** 详情加载中状态（必填） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
  onDisconnect?: (
    c: DockerNetworkContainer,
  ) => void; /** 断开容器回调（可选） */
  onEdit?: (d: DockerNetworkDetail) => void; /** 打开更新配置回调（可选） */
}

export default function NetworkDetailDrawer({
  open,
  detail,
  loading,
  onClose,
  onDisconnect,
  onEdit,
}: Props) {
  const tags = detail ? switchTags(detail) : [];
  return (
    <Drawer
      title={detail ? `网络详情 ${detail.name}` : "网络详情"}
      open={open}
      size={760}
      onClose={onClose}
      loading={loading}
      extra={
        detail && onEdit ? (
          <Space>
            <Button
              size="small"
              type="primary"
              icon={<EditOutlined />}
              onClick={() => onEdit(detail)}
            >
              更新配置
            </Button>
          </Space>
        ) : null
      }
    >
      {detail && (
        <>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="名称" span={2}>
              {detail.name}
            </Descriptions.Item>
            <Descriptions.Item label="归属引擎" span={2}>
              {detail.engine || "docker"}
              {detail.endpoint ? ` · ${detail.endpoint}` : ""}
            </Descriptions.Item>
            <Descriptions.Item label="网络 ID" span={2}>
              <Text copyable>{detail.id}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="驱动">
              {detail.driver || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="作用域">
              {detail.scope || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="创建时间" span={2}>
              {detailTime(detail.created)}
            </Descriptions.Item>
            <Descriptions.Item label="类型" span={2}>
              {tags.length === 0
                ? "-"
                : tags.map((name) => (
                    <Tag key={name} color="blue">
                      {name}
                    </Tag>
                  ))}
            </Descriptions.Item>
            <Descriptions.Item label="IPAM 驱动" span={2}>
              {detail.ipam_driver || "-"}
            </Descriptions.Item>
            {detail.config_from && (
              <Descriptions.Item label="配置来源" span={2}>
                {detail.config_from}
              </Descriptions.Item>
            )}
          </Descriptions>

          <DetailTable
            title="子网"
            rows={detail.subnets}
            columns={subnetColumns}
            rowKey={(r) => r.subnet}
            empty="无子网配置"
          />
          {/* 分配状态紧随子网配置，标题省略（语义已由上一张表承载） */}
          {detail.subnet_stats.length > 0 && (
            <DetailTable
              className="docker-subnet-stats"
              showTitle={false}
              title="地址分配"
              rows={detail.subnet_stats}
              columns={subnetStatColumns}
              rowKey={(r) => r.subnet}
              empty="无地址分配数据"
            />
          )}
          <DetailTable
            title="已连接容器"
            rows={detail.containers}
            columns={containerColumns(onDisconnect)}
            rowKey={(r) => r.id}
            empty="无容器连接"
          />
          <StringList
            title="驱动选项"
            items={detail.options}
            empty="无驱动选项"
          />
          <StringList
            title="IPAM 选项"
            items={detail.ipam_options}
            empty="无 IPAM 选项"
          />
          <StringList title="标签" items={detail.labels} empty="无标签" />
        </>
      )}
    </Drawer>
  );
}
