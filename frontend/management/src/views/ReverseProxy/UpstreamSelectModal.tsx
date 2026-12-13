/** 上游选择二级弹窗：名称模糊搜索 + 服务端分页表格（大数量场景） */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Input,
  Modal,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { SearchOutlined } from "@ant-design/icons";
import { getUpstreamList } from "@/api/upstream";
import type { UpstreamItem } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";

interface UpstreamSelectModalProps {
  open: boolean; /** 弹窗是否打开（必填） */
  onClose: () => void; /** 关闭回调（必填） */
  onPicked: (uuid: string, name: string) => void; /** 确定选择回调（必填） */
}

/** 弹窗内每页条数（服务端分页） */
const PAGE_SIZE = 10;

export default function UpstreamSelectModal({
  open,
  onClose,
  onPicked,
}: UpstreamSelectModalProps) {
  const [rows, setRows] = useState<UpstreamItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [keyword, setKeyword] = useState("");
  const [searchText, setSearchText] = useState("");
  const [loading, setLoading] = useState(false);
  const [picked, setPicked] = useState<UpstreamItem | null>(null);

  const load = useCallback(async (p: number, kw: string) => {
    setLoading(true);
    try {
      const res = await getUpstreamList({
        page: p,
        size: PAGE_SIZE,
        like_name: kw || undefined,
      });
      setRows(res.list || []);
      setTotal(res.total || 0);
    } catch (err) {
      message.error(reportError(err, "加载上游列表失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  // 打开时重置搜索与选择并加载第一页
  useEffect(() => {
    if (!open) {
      return;
    }
    setPicked(null);
    setPage(1);
    setKeyword("");
    setSearchText("");
    load(1, "");
  }, [open, load]);

  const handleSearch = (kw: string) => {
    const v = kw.trim();
    setKeyword(v);
    setSearchText(v);
    setPage(1);
    load(1, v);
  };

  const columns: ColumnsType<UpstreamItem> = [
    {
      title: "上游组",
      dataIndex: "name",
      render: (v: string) => <Typography.Text strong>{v}</Typography.Text>,
    },
    {
      title: "协议",
      dataIndex: "protocol",
      width: 90,
      render: (v: string) => <Tag>{v || "http"}</Tag>,
    },
    {
      title: "后端节点",
      dataIndex: "dial",
      ellipsis: true,
      render: (v?: string) =>
        v ? (
          <Typography.Text code ellipsis style={{ maxWidth: 240 }}>
            {v}
          </Typography.Text>
        ) : (
          "-"
        ),
    },
    {
      title: "负载均衡",
      dataIndex: "load_balance",
      width: 100,
      render: (v: string) => {
        const labels: Record<string, string> = {
          round_robin: "轮询",
          ip_hash: "IP 哈希",
          least_conn: "最少连接",
          random: "随机",
        };
        return labels[v || "round_robin"] || v || "轮询";
      },
    },
    {
      title: "可用",
      key: "usable",
      width: 80,
      render: (_, r) =>
        r.dial ? (
          <Tag color="green">可用</Tag>
        ) : (
          <Tag color="red">无启用节点</Tag>
        ),
    },
  ];

  return (
    <Modal
      title="选择上游"
      open={open}
      onCancel={onClose}
      width={640}
      destroyOnHidden
      footer={[
        <Button key="cancel" onClick={onClose}>
          取消
        </Button>,
        <Button
          key="ok"
          type="primary"
          disabled={!picked}
          onClick={() => picked && onPicked(picked.uuid, picked.name)}
        >
          确定
        </Button>,
      ]}
    >
      <Space.Compact style={{ width: "100%", marginBottom: 12 }}>
        <Input
          allowClear
          prefix={<SearchOutlined />}
          placeholder="按上游组名称模糊搜索"
          value={searchText}
          onChange={(e) => setSearchText(e.target.value)}
          onPressEnter={() => handleSearch(searchText)}
        />
        <Button type="primary" onClick={() => handleSearch(searchText)}>
          搜索
        </Button>
      </Space.Compact>
      <Table
        rowKey="uuid"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={rows}
        rowSelection={{
          type: "radio",
          selectedRowKeys: picked ? [picked.uuid] : [],
          getCheckboxProps: (record) => ({ disabled: !record.dial }),
          onChange: (_, selectedRows) => setPicked(selectedRows[0] || null),
        }}
        onRow={(record) => ({
          onClick: () => {
            if (record.dial) setPicked(record);
          },
        })}
        pagination={{
          current: page,
          pageSize: PAGE_SIZE,
          total,
          showSizeChanger: false,
          showTotal: (t) => `共 ${t} 条`,
          onChange: (p) => {
            setPage(p);
            load(p, keyword);
          },
        }}
      />
    </Modal>
  );
}
