/**
 * Docker 镜像仓库管理
 *
 * 托管私有镜像源：仓库地址 + 登录凭据（密码密文落库，接口不回传），
 * 支持连通性检测（认证仓库走 daemon /auth，匿名仓库探测 /v2/ 端点）。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Card,
  Popconfirm,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import {
  checkDockerRegistry,
  getDockerRegistries,
  removeDockerRegistry,
} from "@/api/container_registry";
import type { DockerRegistryItem } from "@/types/container/registry";
import { formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";
import RegistryEditModal from "./RegistryEditModal";

/** 检测状态展示元数据 */
const STATUS_META: Record<string, { color: string; text: string }> = {
  success: { color: "success", text: "检测通过" },
  fail: { color: "error", text: "检测失败" },
  unknown: { color: "default", text: "未检测" },
};

export default function RegistryTab() {
  const [rows, setRows] = useState<DockerRegistryItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [checkingId, setCheckingId] = useState<number | null>(null);
  const [editOpen, setEditOpen] = useState(false);
  const [target, setTarget] = useState<DockerRegistryItem | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getDockerRegistries());
    } catch (err) {
      message.error(reportError(err, "查询镜像仓库失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  /** 连通性检测：用返回的最新条目原地替换，避免整表刷新 */
  const handleCheck = async (record: DockerRegistryItem) => {
    setCheckingId(record.id);
    try {
      const latest = await checkDockerRegistry(record.id);
      setRows((prev) => prev.map((r) => (r.id === latest.id ? latest : r)));
      if (latest.status === "success") {
        message.success(`仓库 ${latest.url} 检测通过`);
      } else {
        message.warning(`仓库 ${latest.url} 检测失败：${latest.message}`);
      }
    } catch (err) {
      message.error(reportError(err, "检测镜像仓库失败"));
    } finally {
      setCheckingId(null);
    }
  };

  const handleRemove = async (record: DockerRegistryItem) => {
    try {
      await removeDockerRegistry(record.id);
      message.success(`已删除仓库 ${record.name}`);
      load();
    } catch (err) {
      message.error(reportError(err, "删除镜像仓库失败"));
    }
  };

  const columns: ColumnsType<DockerRegistryItem> = [
    { title: "名称", dataIndex: "name", width: 160, ellipsis: true },
    {
      title: "地址",
      dataIndex: "url",
      ellipsis: true,
      render: (v: string, record) => (
        <Tooltip title={`docker pull ${record.protocol}://${v}/xxx`}>
          <Typography.Text code copyable>
            {v}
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
              <Tag color="warning" style={{ marginLeft: 8 }}>
                缺少密码
              </Tag>
            )}
          </span>
        ) : (
          <Tag>匿名</Tag>
        ),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 140,
      render: (status: string, record) => {
        const meta = STATUS_META[status] || STATUS_META.unknown;
        return (
          <Tooltip title={record.message || undefined}>
            <Tag color={meta.color}>{meta.text}</Tag>
          </Tooltip>
        );
      },
    },
    {
      title: "更新时间",
      dataIndex: "updated",
      width: 170,
      render: (v?: number) => formatDateTime((v || 0) * 1000),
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
            onClick={() => handleCheck(record)}
          >
            检测
          </Button>
          <Button
            type="link"
            size="small"
            onClick={() => {
              setTarget(record);
              setEditOpen(true);
            }}
          >
            编辑
          </Button>
          <Popconfirm
            title="删除镜像仓库"
            description={`确定删除 ${record.name}？仅删除面板记录，不影响引擎侧已保存的凭据`}
            onConfirm={() => handleRemove(record)}
          >
            <Button type="link" size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <Card
      title="镜像仓库"
      extra={
        <Space>
          <Button icon={<ReloadOutlined />} onClick={load}>
            刷新
          </Button>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setTarget(null);
              setEditOpen(true);
            }}
          >
            新增仓库
          </Button>
        </Space>
      }
    >
      <Table<DockerRegistryItem>
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        pagination={false}
        locale={{ emptyText: "尚未添加镜像仓库；私有镜像拉取可先在此托管凭据" }}
      />
      {/* 新增 / 编辑仓库弹窗：target=null 为新增 */}
      <RegistryEditModal
        open={editOpen}
        target={target}
        onCancel={() => setEditOpen(false)}
        onDone={() => {
          setEditOpen(false);
          load();
        }}
      />
    </Card>
  );
}
