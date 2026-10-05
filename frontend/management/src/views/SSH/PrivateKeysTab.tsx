/**
 * SSH 私钥管理标签页（交互对齐 1Panel 密钥管理）
 *
 * 管理目标用户（默认 root）~/.ssh 下的私钥文件：
 * 顶部提示生效用户；工具栏创建 / 同步 / 批量删除；勾选多行删除；
 * 「详情」弹窗按 密码 / 公钥 / 私钥 三行展示，公私钥支持复制与下载。
 */
import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import {
  Alert,
  Button,
  Dropdown,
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
  CopyOutlined,
  DeleteOutlined,
  DownloadOutlined,
  InfoCircleOutlined,
  MoreOutlined,
  PlusOutlined,
  SyncOutlined,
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
import { downloadBlob, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";
import CreatePrivateKeyModal from "./CreatePrivateKeyModal";
import "./ssh.css";

interface Props {
  env: SSHEnvironment | null;
}

/** 算法展示名：ssh-ed25519 → ed25519 */
function keyKind(type: string): string {
  return type.replace(/^ssh-/, "");
}

export default function PrivateKeysTab({ env }: Props) {
  const [list, setList] = useState<SSHPrivateKey[]>([]);
  const [home, setHome] = useState("");
  const [loading, setLoading] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);
  const [createOpen, setCreateOpen] = useState(false);
  const [detail, setDetail] = useState<SSHPrivateKeyDetailResult | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getSSHPrivateKeys("root");
      setList(res.list || []);
      setHome(res.home || "");
      setSelected([]);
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

  /** 批量删除勾选的私钥（逐个调用，失败不阻断其余） */
  const removeSelected = async () => {
    let ok = 0;
    let failed = 0;
    for (const name of selected) {
      try {
        await deleteSSHPrivateKey(name);
        ok++;
      } catch {
        failed++;
      }
    }
    if (failed > 0) {
      message.warning(`已删除 ${ok} 个，${failed} 个删除失败`);
    } else {
      message.success(`已删除 ${ok} 个私钥`);
    }
    load();
  };

  const downloadKey = (d: SSHPrivateKeyDetailResult, pub: boolean) => {
    const name = d.item.name + (pub ? ".pub" : ``);
    download(pub ? d.public_key : d.private_key, name);
  };

  const columns: ColumnsType<SSHPrivateKey> = [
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

  /** 详情弹窗的标签 / 内容行（对齐 1Panel 的密钥信息两列布局） */
  const renderRow = (label: string, content: ReactNode) => (
    <tr key={label}>
      <td className="ssh-keyinfo-label">{label}</td>
      <td className="ssh-keyinfo-value">{content}</td>
    </tr>
  );

  const actionButtons = (pub: boolean, disabled: boolean) => (
    <Space size={4}>
      <Button
        size="small"
        icon={<CopyOutlined />}
        disabled={disabled}
        onClick={async () => {
          if (!detail) return;
          await copy(
            pub ? detail.public_key : detail.private_key,
            pub ? "公钥" : "私钥",
          );
        }}
      >
        复制
      </Button>
      <Button
        size="small"
        icon={<DownloadOutlined />}
        disabled={disabled}
        onClick={() => detail && downloadKey(detail, pub)}
      >
        下载
      </Button>
    </Space>
  );

  return (
    <div>
      <Alert
        type="info"
        showIcon
        icon={<InfoCircleOutlined />}
        message={`当前密钥信息仅对用户 root 生效${home ? `（${home}/.ssh）` : ""}`}
        style={{ marginBottom: 12 }}
      />
      <Space className="ssh-toolbar" wrap>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={!env?.can_manage}
          onClick={() => setCreateOpen(true)}
        >
          创建
        </Button>
        <Button icon={<SyncOutlined />} onClick={load} loading={loading}>
          同步
        </Button>
        <Popconfirm
          title={`删除选中的 ${selected.length} 个私钥？`}
          description="将连同同名公钥一并删除，删除后不可恢复"
          onConfirm={removeSelected}
          disabled={selected.length === 0 || !env?.can_manage}
        >
          <Button
            danger
            icon={<DeleteOutlined />}
            disabled={selected.length === 0 || !env?.can_manage}
          >
            删除
          </Button>
        </Popconfirm>
      </Space>
      <Table<SSHPrivateKey>
        rowKey="name"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={list}
        pagination={false}
        rowSelection={{
          selectedRowKeys: selected,
          onChange: (keys) => setSelected(keys as string[]),
          getCheckboxProps: () => ({ disabled: !env?.can_manage }),
        }}
        locale={{
          emptyText: (
            <Empty description="暂无私钥，点击「创建」在线生成并保存" />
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
        title={`密钥信息${detail ? `：${detail.item.name}` : ""}`}
        width={640}
        footer={<Button onClick={() => setDetail(null)}>取消</Button>}
        onCancel={() => setDetail(null)}
      >
        {detail && (
          <table className="ssh-keyinfo-table">
            <tbody>
              {renderRow("名称", detail.item.name)}
              {renderRow(
                "加密方式",
                <Tag color="blue">{keyKind(detail.item.type)}</Tag>,
              )}
              {renderRow("指纹", detail.item.fingerprint || "-")}
              {renderRow(
                "密码",
                detail.item.encrypted ? (
                  <Tag color="orange">已设置口令（面板不保存口令）</Tag>
                ) : (
                  "-"
                ),
              )}
              {renderRow("公钥", actionButtons(true, !detail.public_key))}
              {renderRow("私钥", actionButtons(false, false))}
            </tbody>
          </table>
        )}
      </Modal>
    </div>
  );
}
