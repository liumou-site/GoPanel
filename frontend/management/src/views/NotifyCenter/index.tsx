/** 通知中心：站内消息统一纳管（筛选 / 标记已读 / 删除） */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  CheckOutlined,
  DeleteOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import {
  deleteNotifyMessage,
  listNotifyMessages,
  markNotifyRead,
} from "@/api/notify";
import type {
  NotifyLevel,
  NotifyMessage,
  NotifyReadFilter,
} from "@/types/notify/response";
import { reportError } from "@/utils/error";
import { formatDateTime } from "@/utils/format";
import { NotifyLevelTag, NotifyNodeTag } from "@/utils/notify";

/** 页大小可选项 */
const PAGE_SIZES = ["10", "20", "50"];

export default function NotifyCenter() {
  const [rows, setRows] = useState<NotifyMessage[]>([]);
  const [loading, setLoading] = useState(false);
  const [total, setTotal] = useState(0);
  const [unread, setUnread] = useState(0);
  // 多节点部署（本机之外还有受管节点）才显示节点标签列：单机下所有消息
  // 都来自本机，一列「本机」是纯噪音
  const [multiNode, setMultiNode] = useState(false);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(20);
  const [level, setLevel] = useState<NotifyLevel | "">("");
  const [read, setRead] = useState<NotifyReadFilter>("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listNotifyMessages({ page, size, level, read });
      setRows(res.list || []);
      setTotal(res.total || 0);
      setUnread(res.unread || 0);
      setMultiNode(!!res.multi_node);
    } catch (err) {
      message.error(reportError(err, "加载通知列表失败"));
    } finally {
      setLoading(false);
    }
  }, [page, size, level, read]);

  useEffect(() => {
    load();
  }, [load]);

  const handleRead = async (m: NotifyMessage) => {
    try {
      await markNotifyRead(m.id);
      message.success("已标记已读");
      load();
    } catch (err) {
      message.error(reportError(err, "标记已读失败"));
    }
  };

  const handleReadAll = async () => {
    try {
      const res = await markNotifyRead(0);
      message.success(`已全部标记已读（${res.marked} 条）`);
      load();
    } catch (err) {
      message.error(reportError(err, "全部已读失败"));
    }
  };

  const handleDelete = async (m: NotifyMessage) => {
    try {
      await deleteNotifyMessage(m.id);
      message.success("已删除");
      // 删除当前页最后一条后回退一页，避免停留在空页
      if (rows.length === 1 && page > 1) {
        setPage(page - 1);
      } else {
        load();
      }
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns: ColumnsType<NotifyMessage> = [
    {
      title: "级别",
      dataIndex: "level",
      width: 90,
      render: (v: NotifyLevel) => <NotifyLevelTag level={v} />,
    },
    ...(multiNode
      ? [
          {
            title: "节点",
            dataIndex: "node_uuid",
            width: 110,
            render: (_: string, record: NotifyMessage) => (
              <NotifyNodeTag msg={record} />
            ),
          },
        ]
      : []),
    {
      title: "标题",
      dataIndex: "title",
      width: 260,
      render: (v: string, record) => (
        <Space size={6}>
          {!record.read && <Tag color="processing">未读</Tag>}
          <Typography.Text strong={!record.read} ellipsis>
            {v}
          </Typography.Text>
        </Space>
      ),
    },
    {
      title: "内容",
      dataIndex: "content",
      render: (v: string) =>
        v ? (
          <Tooltip
            title={
              <pre style={{ margin: 0, maxWidth: 360, whiteSpace: "pre-wrap" }}>
                {v}
              </pre>
            }
          >
            <Typography.Text
              type="secondary"
              ellipsis
              style={{ maxWidth: 420 }}
            >
              {v}
            </Typography.Text>
          </Tooltip>
        ) : (
          "-"
        ),
    },
    {
      title: "时间",
      dataIndex: "created_at",
      width: 170,
      render: (v: number) => formatDateTime(v * 1000),
    },
    {
      title: "操作",
      width: 160,
      render: (_, record) => (
        <Space size={4}>
          {!record.read && (
            <Button
              type="link"
              size="small"
              icon={<CheckOutlined />}
              onClick={() => handleRead(record)}
            >
              已读
            </Button>
          )}
          <Popconfirm
            title="删除该通知？"
            onConfirm={() => handleDelete(record)}
          >
            <Button type="link" size="small" danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <PageTitle
        title="通知中心"
        subTitle="站内消息统一纳管：全部通知在此查看与管理"
      />
      <Space wrap style={{ marginBottom: 16 }}>
        <Select
          placeholder="级别"
          value={level || undefined}
          onChange={(v) => {
            setLevel((v ?? "") as NotifyLevel | "");
            setPage(1);
          }}
          style={{ width: 120 }}
          allowClear
          options={[
            { value: "info", label: "信息" },
            { value: "warn", label: "警告" },
            { value: "error", label: "错误" },
          ]}
        />
        <Select
          placeholder="已读状态"
          value={read || undefined}
          onChange={(v) => {
            setRead((v ?? "") as NotifyReadFilter);
            setPage(1);
          }}
          style={{ width: 120 }}
          allowClear
          options={[
            { value: "unread", label: "未读" },
            { value: "read", label: "已读" },
          ]}
        />
        <Button onClick={load} icon={<ReloadOutlined />}>
          刷新
        </Button>
        <Button onClick={handleReadAll} disabled={unread === 0}>
          全部已读{unread > 0 ? `（${unread}）` : ""}
        </Button>
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        pagination={{
          current: page,
          pageSize: size,
          total,
          showSizeChanger: true,
          pageSizeOptions: PAGE_SIZES,
          showTotal: (t) => `共 ${t} 条`,
          onChange: (p, s) => {
            setPage(p);
            setSize(s);
          },
        }}
      />
    </div>
  );
}
