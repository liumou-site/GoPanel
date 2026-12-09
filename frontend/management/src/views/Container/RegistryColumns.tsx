/** 镜像仓库列表列定义（访问状态与登录状态分开展示）。 */
import { Button, Popconfirm, Space, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { DockerRegistryItem } from "@/types/container/registry";
import { formatDateTime } from "@/utils/format";
import RegistryStatusTag from "./RegistryStatusTag";
import {
  REGISTRY_AUTH_STATUS_META,
  REGISTRY_NETWORK_STATUS_META,
} from "./registryMeta";

interface ColumnActions {
  checkingId: number | null;
  onCheck: (record: DockerRegistryItem) => void;
  onEdit: (record: DockerRegistryItem) => void;
  onRemove: (record: DockerRegistryItem) => void;
}

/** 生成仓库列表列；操作列复用父组件传入的检测、编辑与删除回调。 */
export function buildRegistryColumns({
  checkingId,
  onCheck,
  onEdit,
  onRemove,
}: ColumnActions): ColumnsType<DockerRegistryItem> {
  return [
    { title: "名称", dataIndex: "name", width: 160, ellipsis: true },
    {
      title: "地址",
      dataIndex: "url",
      ellipsis: true,
      render: (value: string, record) => (
        <Tooltip title={`docker pull ${record.protocol}://${value}/xxx`}>
          <Typography.Text code copyable>
            {value}
          </Typography.Text>
        </Tooltip>
      ),
    },
    { title: "协议", dataIndex: "protocol", width: 90 },
    {
      title: "认证",
      dataIndex: "auth",
      width: 160,
      render: (auth: boolean, record) =>
        auth ? (
          <span>
            {record.username}
            {!record.has_auth && (
              <Tag color="warning" className="registry-auth-missing">
                缺少密码
              </Tag>
            )}
          </span>
        ) : (
          <Tag>匿名</Tag>
        ),
    },
    {
      title: "绑定引擎",
      dataIndex: "engines",
      width: 180,
      render: (engines: string[] | undefined) =>
        engines?.length ? (
          <Space size={2} wrap>
            {engines.map((endpoint) => (
              <Tooltip key={endpoint} title={endpoint}>
                <Tag>{endpoint.split("/").slice(-1)[0] || endpoint}</Tag>
              </Tooltip>
            ))}
          </Space>
        ) : (
          <Tooltip title="凭据只对当前默认引擎生效">
            <Tag>仅默认引擎</Tag>
          </Tooltip>
        ),
    },
    {
      title: "访问状态",
      dataIndex: "network_status",
      width: 120,
      render: (status: string, record) => (
        <RegistryStatusTag
          meta={REGISTRY_NETWORK_STATUS_META[status]}
          message={record.network_message}
        />
      ),
    },
    {
      title: "登录状态",
      dataIndex: "auth_status",
      width: 120,
      render: (status: string, record) => (
        <RegistryStatusTag
          meta={REGISTRY_AUTH_STATUS_META[status]}
          message={record.auth_message}
        />
      ),
    },
    {
      title: "更新时间",
      dataIndex: "updated",
      width: 170,
      render: (value?: number) => formatDateTime((value || 0) * 1000),
    },
    {
      title: "操作",
      key: "actions",
      width: 220,
      render: (_, record) => (
        <Space size={4}>
          <Button
            type="link"
            size="small"
            loading={checkingId === record.id}
            onClick={() => onCheck(record)}
          >
            检测
          </Button>
          <Button type="link" size="small" onClick={() => onEdit(record)}>
            编辑
          </Button>
          <Popconfirm
            title="删除镜像仓库"
            description={`确定删除 ${record.name}？仅删除面板记录，不影响引擎侧已保存的凭据`}
            onConfirm={() => onRemove(record)}
          >
            <Button type="link" size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}
