/** 实例列表列定义（纯视图，见 InstancesTab） */
import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import { CodeOutlined, SyncOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type { DatabaseView } from "@/types/database/response";
import { engineColor, engineLabel } from "./engineLabel";

const TYPE_LABEL: Record<string, string> = {
  mysql: "MySQL",
  mariadb: "MariaDB",
  postgresql: "PostgreSQL",
  redis: "Redis",
  valkey: "Valkey",
  mongodb: "MongoDB",
};

/** 支持「同步库列表」的类型 */
const SYNCABLE = ["mysql", "mariadb", "postgresql", "mongodb"];

export interface InstanceColumnActions {
  syncingUuid: string | null;
  connTerminalUuid: string | null;
  onSync: (row: DatabaseView) => void;
  onTerminal: (row: DatabaseView) => void;
  onEdit: (row: DatabaseView) => void;
  onDelete: (row: DatabaseView) => void;
}

/** buildInstanceColumns 组装实例列表列（操作列回调由调用方注入） */
export function buildInstanceColumns(
  a: InstanceColumnActions,
): ColumnsType<DatabaseView> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      width: 140,
      render: (v: string) => <b>{v}</b>,
    },
    {
      title: "类型",
      dataIndex: "type",
      width: 120,
      render: (v: string) => <Tag color="blue">{TYPE_LABEL[v] ?? v}</Tag>,
    },
    {
      title: "来源",
      dataIndex: "from",
      width: 190,
      render: (v: string, r: DatabaseView) =>
        v === "local" ? (
          <Space size={4} wrap>
            <Tag>本机容器</Tag>
            {r.engine ? (
              <Tag color={engineColor(r.engine)}>
                {engineLabel(r.engine, r.engine_owner)}
              </Tag>
            ) : (
              <Tooltip title="历史实例未记录引擎，操作时按容器名自动解析；编辑保存后写入">
                <Tag>自动</Tag>
              </Tooltip>
            )}
          </Space>
        ) : v === "host" ? (
          <Tag color="purple">宿主机</Tag>
        ) : (
          <Tag color="orange">远程</Tag>
        ),
    },
    { title: "版本", dataIndex: "version", width: 90 },
    {
      title: "地址",
      width: 200,
      render: (_: unknown, r: DatabaseView) =>
        String(r.address || "").startsWith("/") ? (
          <Tooltip title={`Unix Socket 连接，端口不生效 (${r.address})`}>
            <Tag color="cyan">Unix Socket</Tag>
          </Tooltip>
        ) : (
          `${r.address}:${r.port}`
        ),
    },
    { title: "管理账号", dataIndex: "username", width: 130 },
    {
      title: "TLS",
      dataIndex: "ssl",
      width: 70,
      render: (v: boolean) => (v ? <Tag color="green">TLS</Tag> : "-"),
    },
    { title: "描述", dataIndex: "description", ellipsis: true },
    {
      title: "操作",
      width: 300,
      render: (_: unknown, r: DatabaseView) => (
        <Space>
          {SYNCABLE.includes(r.type) && (
            <Tooltip title="将实例内实际数据库同步到面板记录">
              <Button
                size="small"
                icon={<SyncOutlined />}
                loading={a.syncingUuid === r.uuid}
                onClick={() => a.onSync(r)}
              >
                同步
              </Button>
            </Tooltip>
          )}
          <Tooltip title="用面板保存的凭据打开数据库命令行（自动登录）">
            <Button
              size="small"
              icon={<CodeOutlined />}
              loading={a.connTerminalUuid === r.uuid}
              onClick={() => a.onTerminal(r)}
            >
              终端
            </Button>
          </Tooltip>
          <Button size="small" onClick={() => a.onEdit(r)}>
            编辑
          </Button>
          <Popconfirm
            title="删除该实例？"
            description="将级联清理面板内关联的库/账号/授权记录（不影响实例本身）"
            onConfirm={() => a.onDelete(r)}
          >
            <Button size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}
