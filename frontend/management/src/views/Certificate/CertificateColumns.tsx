/** 证书列表表格列定义 */
import { Button, Popconfirm, Space, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  DeleteOutlined,
  DownloadOutlined,
  EditOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import type { CertificateItem } from "@/types/certificate/response";
import { formatDateTime } from "@/utils/format";

const { Text } = Typography;

/** 有效期状态标签：已过期 / 即将到期（30 天内）/ 正常 */
function expiryTag(record: CertificateItem) {
  if (record.expired) {
    return <Tag color="red">已过期</Tag>;
  }
  if (record.expires_in >= 0 && record.expires_in <= 30) {
    return <Tag color="orange">剩余 {record.expires_in} 天</Tag>;
  }
  return <Tag color="green">有效</Tag>;
}

interface CertificateColumnsProps {
  onEdit: (record: CertificateItem) => void; /** 编辑回调（必填） */
  onRenew: (record: CertificateItem) => void; /** 续期回调（必填） */
  onDelete: (record: CertificateItem) => void; /** 删除回调（必填） */
  onExport: (
    record: CertificateItem,
  ) => void; /** 导出回调（必填，打开导出弹窗选择格式） */
}

/** 来源标签：私有 CA / 云平台 / 手工导入 */
function sourceTag(record: CertificateItem) {
  if (record.source === "acme") {
    return <Tag color="geekblue">{record.ca_name || "云平台签发"}</Tag>;
  }
  return (
    <Tag color={record.self_signed ? "blue" : "purple"}>
      {record.source_name}
    </Tag>
  );
}

export function CertificateColumns({
  onEdit,
  onRenew,
  onDelete,
  onExport,
}: CertificateColumnsProps): ColumnsType<CertificateItem> {
  return [
    { title: "ID", dataIndex: "id", width: 60 },
    {
      title: "名称",
      dataIndex: "name",
      width: 160,
      render: (v: string, record) => (
        <Space orientation="vertical" size={0}>
          <Text strong>{v}</Text>
          {sourceTag(record)}
        </Space>
      ),
    },
    {
      title: "覆盖域名",
      dataIndex: "domains",
      render: (domains: string[]) => (
        <Space size={4} wrap>
          {(domains || []).map((d) => (
            <Tag key={d}>{d}</Tag>
          ))}
        </Space>
      ),
    },
    {
      title: "有效期",
      dataIndex: "not_after",
      width: 230,
      render: (v: number, record) => (
        <Space orientation="vertical" size={0}>
          <span>{v ? formatDateTime(v * 1000) : "-"}</span>
          <Space size={4} wrap>
            {expiryTag(record)}
            {record.source === "acme" &&
              (record.auto_renewable ? (
                <Tooltip title={`自动续签节点：${record.renew_node_label}`}>
                  <Tag color="green">自动续签</Tag>
                </Tooltip>
              ) : (
                <Tag>未开启续签</Tag>
              ))}
          </Space>
          {record.last_error && (
            <Tooltip title={record.last_error}>
              <Tag color="red">上次续期失败</Tag>
            </Tooltip>
          )}
        </Space>
      ),
    },
    {
      title: "指纹",
      dataIndex: "fingerprint",
      width: 150,
      render: (v: string) =>
        v ? (
          <Tooltip title={v}>
            <span className="cert-fingerprint">{v.slice(0, 17)}…</span>
          </Tooltip>
        ) : (
          "-"
        ),
    },
    {
      title: "引用站点",
      dataIndex: "bound_count",
      width: 90,
      render: (v: number) => <Tag color="blue">{v || 0}</Tag>,
    },
    {
      title: "操作",
      width: 250,
      render: (_, record) => (
        <Space size={4}>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => onEdit(record)}
          >
            编辑
          </Button>
          {(record.self_signed || record.source === "acme") && (
            <Popconfirm
              title={
                record.source === "acme"
                  ? "立即重新走云平台签发并覆盖当前证书？"
                  : "用私有 CA 重新签发该证书？"
              }
              onConfirm={() => onRenew(record)}
            >
              <Button type="link" size="small" icon={<ReloadOutlined />}>
                续期
              </Button>
            </Popconfirm>
          )}
          <Button
            type="link"
            size="small"
            icon={<DownloadOutlined />}
            onClick={() => onExport(record)}
          >
            导出
          </Button>
          <Popconfirm
            title="确定删除该证书吗？被站点引用时无法删除。"
            onConfirm={() => onDelete(record)}
          >
            <Button type="link" size="small" danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}
