/**
 * SSH 私钥管理标签页
 *
 * 管理目标用户（默认 root）~/.ssh 下的私钥文件：
 * 查看指纹与加密状态、创建（生成并落盘）、查看/下载私钥内容、删除。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Empty,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  DeleteOutlined,
  DownloadOutlined,
  EyeOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  deleteSSHPrivateKey,
  getSSHPrivateKey,
  getSSHPrivateKeys,
} from "@/api/ssh";
import type {
  SSHEnvironment,
  SSHPrivateKey,
  SSHPrivateKeyDetailResult,
} from "@/types/ssh/response";
import { copyToClipboard } from "@/utils/clipboard";
import { downloadBlob, formatBytes, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";
import CreatePrivateKeyModal from "./CreatePrivateKeyModal";
import "./ssh.css";

interface Props {
  env: SSHEnvironment | null;
}

export default function PrivateKeysTab({ env }: Props) {
  const [list, setList] = useState<SSHPrivateKey[]>([]);
  const [home, setHome] = useState("");
  const [loading, setLoading] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [detail, setDetail] = useState<SSHPrivateKeyDetailResult | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getSSHPrivateKeys("root");
      setList(res.list || []);
      setHome(res.home || "");
    } catch (err) {
      message.error(reportError(err, "读取私钥列表失败"));
      setList([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const copy = async (text: string, label: string) => {
    const ok = await copyToClipboard(text);
    if (ok) {
      message.success(`${label}已复制`);
    } else {
      message.error("复制失败，请手动选择文本复制");
    }
  };

  const download = (text: string, filename: string) => {
    downloadBlob(new Blob([text], { type: "text/plain" }), filename);
  };

  const openDetail = async (record: SSHPrivateKey) => {
    setDetailLoading(true);
    setDetail(null);
    try {
      const res = await getSSHPrivateKey(record.name);
      setDetail(res);
    } catch (err) {
      message.error(reportError(err, "读取私钥失败"));
    } finally {
      setDetailLoading(false);
    }
  };

  const remove = async (record: SSHPrivateKey) => {
    try {
      await deleteSSHPrivateKey(record.name);
      message.success("私钥已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns: ColumnsType<SSHPrivateKey> = [
    {
      title: "名称",
      dataIndex: "name",
      width: 200,
      render: (value: string) => (
        <Typography.Text className="ssh-mono">{value}</Typography.Text>
      ),
    },
    {
      title: "算法",
      dataIndex: "type",
      width: 150,
      render: (value: string) => <Tag color="blue">{value}</Tag>,
    },
    {
      title: "指纹",
      dataIndex: "fingerprint",
      width: 300,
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
      title: "口令加密",
      dataIndex: "encrypted",
      width: 90,
      render: (value: boolean) =>
        value ? <Tag color="orange">已加密</Tag> : <Tag>否</Tag>,
    },
    {
      title: "大小",
      dataIndex: "size",
      width: 90,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "更新时间",
      dataIndex: "updated",
      width: 170,
      render: (value: number) => formatDateTime(value),
    },
    {
      title: "操作",
      key: "action",
      width: 160,
      render: (_: unknown, record) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            icon={<EyeOutlined />}
            loading={detailLoading}
            onClick={() => openDetail(record)}
          >
            查看私钥
          </Button>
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

  return (
    <div>
      <Space className="ssh-toolbar" wrap>
        <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
          刷新
        </Button>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={!env?.can_manage}
          onClick={() => setCreateOpen(true)}
        >
          创建私钥
        </Button>
        {home && (
          <Typography.Text type="secondary" className="ssh-mono">
            {home}/.ssh
          </Typography.Text>
        )}
      </Space>
      <Table<SSHPrivateKey>
        rowKey="name"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={list}
        pagination={false}
        locale={{
          emptyText: (
            <Empty description="暂无私钥，点击「创建私钥」在线生成并保存" />
          ),
        }}
      />
      <CreatePrivateKeyModal
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onSuccess={load}
      />
      <Modal
        open={detail !== null || detailLoading}
        title={`私钥 ${detail?.item.name ?? ""}`}
        width={720}
        footer={null}
        onCancel={() => setDetail(null)}
      >
        {detail && (
          <>
            <Typography.Text strong>私钥</Typography.Text>
            <div className="ssh-key-block">{detail.private_key}</div>
            <Space style={{ margin: "8px 0 16px" }}>
              <Button
                size="small"
                icon={<EyeOutlined />}
                onClick={() => copy(detail.private_key, "私钥")}
              >
                复制私钥
              </Button>
              <Button
                size="small"
                icon={<DownloadOutlined />}
                onClick={() => download(detail.private_key, detail.item.name)}
              >
                下载私钥
              </Button>
            </Space>
            {detail.public_key && (
              <>
                <Typography.Text strong>公钥</Typography.Text>
                <div className="ssh-key-block">{detail.public_key}</div>
              </>
            )}
          </>
        )}
      </Modal>
    </div>
  );
}
