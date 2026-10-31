/** 堡垒机主机列表列定义 */
import { Button, Popconfirm, Space, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  ApiOutlined,
  EditOutlined,
  KeyOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import type { BastionHost, BastionGroup } from "@/types/bastion/response";
import { formatDateTime } from "@/utils/format";
import "./bastion.css";

interface ColumnHandlers {
  checkingUuid: string | null; /** 正在检测的主机 UUID（用于 loading） */
  connectingUuid: string | null; /** 正在连接的主机 UUID（用于 loading） */
  copyingUuid: string | null; /** 正在读取私钥口令的主机 UUID（用于 loading） */
  groups: BastionGroup[]; /** 分组列表（用于把 group_uuid 解析为名称） */
  onConnect: (r: BastionHost) => void; /** 连接主机回调 */
  onCheck: (r: BastionHost) => void; /** 检测主机连通性回调 */
  onCopyPassphrase: (r: BastionHost) => void; /** 复制私钥口令回调 */
  onEdit: (r: BastionHost) => void; /** 编辑主机回调 */
  onDelete: (r: BastionHost) => void; /** 删除主机回调 */
}

const STATUS_MAP: Record<string, { color: string; text: string }> = {
  online: { color: "green", text: "在线" },
  offline: { color: "red", text: "离线" },
  unknown: { color: "default", text: "未检测" },
};

export function BastionColumns(h: ColumnHandlers): ColumnsType<BastionHost> {
  const groupNameOf = (uuid: string) =>
    h.groups.find((g) => g.uuid === uuid)?.name;
  return [
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      render: (v: string, r) => (
        <>
          <div>{v}</div>
          {r.group_uuid && <Tag color="blue">{groupNameOf(r.group_uuid)}</Tag>}
        </>
      ),
    },
    {
      title: "地址",
      key: "address",
      render: (_, r) => (
        <span className="bastion-mono">
          {r.username}@{r.host}:{r.port}
        </span>
      ),
    },
    {
      title: "认证",
      dataIndex: "auth_type",
      key: "auth_type",
      render: (v: string, r) => (
        <Space size={4}>
          <Tag color={v === "key" ? "purple" : "geekblue"}>
            {v === "key" ? "密钥" : "密码"}
          </Tag>
          {r.remember_credential === false && (
            <Tooltip title="不保存凭据，连接时临时输入">
              <Tag color="cyan">连接时输入</Tag>
            </Tooltip>
          )}
          {r.remember_credential !== false &&
            v === "password" &&
            !r.has_password && (
              <Tooltip title="未保存密码，请编辑补充">
                <Tag color="orange">缺凭据</Tag>
              </Tooltip>
            )}
          {r.remember_credential !== false && v === "key" && !r.has_key && (
            <Tooltip title="未保存私钥，请编辑补充">
              <Tag color="orange">缺凭据</Tag>
            </Tooltip>
          )}
        </Space>
      ),
    },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      render: (v: string, r) => {
        const s = STATUS_MAP[v] || STATUS_MAP.unknown;
        const tip = r.last_check_at
          ? `最后检测: ${formatDateTime(r.last_check_at * 1000)}${
              r.last_error ? `\n${r.last_error}` : ""
            }`
          : "尚未检测";
        return (
          <Tooltip title={<pre className="bastion-tip">{tip}</pre>}>
            <Tag color={s.color}>{s.text}</Tag>
          </Tooltip>
        );
      },
    },
    {
      title: "备注",
      dataIndex: "remark",
      key: "remark",
      render: (v: string) => v || "-",
    },
    {
      title: "操作",
      key: "actions",
      render: (_, r) => (
        <Space>
          <Button
            size="small"
            type="primary"
            ghost
            icon={<ApiOutlined />}
            loading={h.connectingUuid === r.uuid}
            onClick={() => h.onConnect(r)}
          >
            连接
          </Button>
          <Button
            size="small"
            icon={<ThunderboltOutlined />}
            loading={h.checkingUuid === r.uuid}
            onClick={() => h.onCheck(r)}
          >
            检测
          </Button>
          {r.auth_type === "key" && r.remember_credential !== false && (
            <Tooltip
              title={
                r.has_passphrase
                  ? "复制已托管的私钥口令"
                  : "该主机未设置私钥口令"
              }
            >
              <Button
                size="small"
                icon={<KeyOutlined />}
                loading={h.copyingUuid === r.uuid}
                onClick={() => h.onCopyPassphrase(r)}
              >
                复制口令
              </Button>
            </Tooltip>
          )}
          <Button
            size="small"
            icon={<EditOutlined />}
            onClick={() => h.onEdit(r)}
          >
            编辑
          </Button>
          <Popconfirm title="确认删除该主机？" onConfirm={() => h.onDelete(r)}>
            <Button size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}

/** 安全码操作提示文案 */
export function BastionHint() {
  return (
    <Typography.Text type="secondary">
      开启安全码后，执行连接/检测操作需先校验安全码。
    </Typography.Text>
  );
}
