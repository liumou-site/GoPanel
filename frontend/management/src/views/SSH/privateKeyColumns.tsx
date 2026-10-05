/**
 * SSH 私钥列表的表格列定义，从 PrivateKeysTab.tsx 拆出（单文件 ≤ 300 行门禁，ISSUE #41）。
 */
import {
  Button,
  Dropdown,
  Popconfirm,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  DeleteOutlined,
  DownloadOutlined,
  MoreOutlined,
} from "@ant-design/icons";
import { getSSHPrivateKey } from "@/api/ssh";
import type {
  SSHEnvironment,
  SSHPrivateKey,
  SSHPrivateKeyDetailResult,
} from "@/types/ssh/response";
import { downloadBlob, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";

/** 算法展示名：ssh-ed25519 → ed25519 */
function keyKind(type: string): string {
  return type.replace(/^ssh-/, "");
}

/** 下载私钥 / 公钥文本为文件（pub=true 时追加 .pub 后缀） */
function downloadKey(d: SSHPrivateKeyDetailResult, pub: boolean) {
  const name = d.item.name + (pub ? ".pub" : "");
  downloadBlob(
    new Blob([pub ? d.public_key : d.private_key], { type: "text/plain" }),
    name,
  );
}

interface ColumnActions {
  env: SSHEnvironment | null;
  detailLoading: boolean;
  openDetail: (record: SSHPrivateKey) => void;
  remove: (record: SSHPrivateKey) => void;
}

export function buildPrivateKeyColumns({
  env,
  detailLoading,
  openDetail,
  remove,
}: ColumnActions): ColumnsType<SSHPrivateKey> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      render: (value: string) => (
        <Typography.Text className="ssh-mono">{value}</Typography.Text>
      ),
    },
    {
      title: "加密方式",
      dataIndex: "type",
      width: 120,
      render: (value: string) => <Tag color="blue">{keyKind(value)}</Tag>,
    },
    {
      title: "描述",
      dataIndex: "comment",
      render: (value: string) => value || "-",
    },
    {
      title: "指纹",
      dataIndex: "fingerprint",
      width: 260,
      render: (value: string) =>
        value ? (
          <Typography.Text className="ssh-mono" copyable>
            {value}
          </Typography.Text>
        ) : (
          "-"
        ),
    },
    {
      title: "口令",
      dataIndex: "encrypted",
      width: 90,
      render: (value: boolean) =>
        value ? <Tag color="orange">已加密</Tag> : <Tag>否</Tag>,
    },
    {
      title: "更新时间",
      dataIndex: "updated",
      width: 160,
      render: (value: number) => formatDateTime(value),
    },
    {
      title: "操作",
      key: "action",
      width: 170,
      render: (_: unknown, record) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            loading={detailLoading}
            onClick={() => openDetail(record)}
          >
            详情
          </Button>
          <Dropdown
            menu={{
              items: [
                {
                  key: "download_private",
                  icon: <DownloadOutlined />,
                  onClick: async () => {
                    try {
                      const d = await getSSHPrivateKey(record.name);
                      downloadKey(d, false);
                    } catch (err) {
                      message.error(reportError(err, "读取私钥失败"));
                    }
                  },
                },
                {
                  key: "download_public",
                  icon: <DownloadOutlined />,
                  disabled: !record.has_pub,
                  onClick: async () => {
                    try {
                      const d = await getSSHPrivateKey(record.name);
                      downloadKey(d, true);
                    } catch (err) {
                      message.error(reportError(err, "读取公钥失败"));
                    }
                  },
                },
              ],
            }}
          >
            <Button type="link" size="small" icon={<MoreOutlined />}>
              更多
            </Button>
          </Dropdown>
          <Popconfirm
            title="删除该私钥？"
            description={`将删除 ${record.name} 及同名公钥；删除前请确认已备份或不再使用`}
            onConfirm={() => remove(record)}
            disabled={!env?.can_manage}
          >
            <Button
              type="link"
              danger
              size="small"
              icon={<DeleteOutlined />}
              disabled={!env?.can_manage}
            >
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}
