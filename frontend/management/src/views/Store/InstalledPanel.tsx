/** 已安装应用面板 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
  Checkbox,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, EyeOutlined, StopOutlined } from "@ant-design/icons";
import {
  deleteStoreInstalled,
  getStoreInstalled,
  getStoreInstalledDetail,
  uninstallStoreApp,
} from "@/api/store";
import type {
  StoreInstalledDetail,
  StoreInstalledItem,
} from "@/types/store/response";
import { formatDateTime } from "@/utils/format";
import InstalledDetailModal from "./InstalledDetailModal";

export default function InstalledPanel({
  refreshKey,
  onChanged,
}: {
  refreshKey: number;
  onChanged: () => void;
}) {
  const [rows, setRows] = useState<StoreInstalledItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [detail, setDetail] = useState<StoreInstalledDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(
    async (p = page, ps = pageSize) => {
      setLoading(true);
      try {
        const res = await getStoreInstalled({ page: p, size: ps });
        setRows(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载已安装应用失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize],
  );

  useEffect(() => {
    load(1, pageSize);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey]);

  /** 面板原生卸载：停止并删除容器；数据卷默认保留，可勾选一并删除（compose 声明的卷） */
  const deleteVolumesRef = useRef(false);

  const confirmUninstall = (record: StoreInstalledItem) => {
    deleteVolumesRef.current = false;
    Modal.confirm({
      title: "确认卸载该应用？",
      icon: <StopOutlined />,
      content: (
        <div>
          <p>面板将停止并删除该应用的容器（docker compose down）。</p>
          <p>数据卷默认保留，重装即可还原数据。</p>
          <Checkbox
            defaultChecked={false}
            onChange={(e) => {
              deleteVolumesRef.current = e.target.checked;
            }}
          >
            同时删除 compose 声明的数据卷
          </Checkbox>
        </div>
      ),
      okText: "确认卸载",
      okButtonProps: { danger: true },
      cancelText: "取消",
      onOk: () => handleUninstall(record, deleteVolumesRef.current),
    });
  };

  const handleUninstall = async (
    record: StoreInstalledItem,
    deleteVolumes: boolean,
  ) => {
    try {
      const res = await uninstallStoreApp(record.id, true, deleteVolumes);
      message.success(res.logs ? "卸载完成" : "卸载指令已下发");
      load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "卸载失败"));
    }
  };

  /** 查看安装记录详情（含渲染后的编排文件） */
  const handleDetail = async (record: StoreInstalledItem) => {
    setDetailLoading(true);
    try {
      setDetail(await getStoreInstalledDetail(record.id));
    } catch (err) {
      message.error(reportError(err, "读取详情失败"));
    } finally {
      setDetailLoading(false);
    }
  };

  const handleDelete = async (record: StoreInstalledItem) => {
    try {
      await deleteStoreInstalled(record.id);
      message.success("记录已删除");
      load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "删除记录失败"));
    }
  };

  const columns: ColumnsType<StoreInstalledItem> = [
    { title: "应用", dataIndex: "app_name", render: (v, r) => v || r.ident },
    { title: "标识", dataIndex: "ident", width: 140 },
    {
      title: "版本",
      dataIndex: "version",
      width: 100,
      render: (v: string) => (v ? `v${v}` : "-"),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 110,
      render: (v: string) =>
        v === "installed" ? (
          <Tag color="green">已安装</Tag>
        ) : v === "uninstalled" ? (
          <Tag>已卸载</Tag>
        ) : (
          <Tag color="red">异常</Tag>
        ),
    },
    {
      title: "目录",
      dataIndex: "work_dir",
      ellipsis: true,
      render: (v: string) => (
        <Typography.Text copyable={{ text: v }}>{v}</Typography.Text>
      ),
    },
    {
      title: "安装时间",
      dataIndex: "installed_at",
      width: 180,
      render: (v: number) => (v ? formatDateTime(v) : "-"),
    },
    {
      title: "操作",
      key: "action",
      width: 220,
      render: (_, record) => (
        <Space size="small">
          <Button
            type="link"
            size="small"
            icon={<EyeOutlined />}
            onClick={() => handleDetail(record)}
          >
            详情
          </Button>
          <Button
            type="link"
            size="small"
            icon={<StopOutlined />}
            onClick={() => confirmUninstall(record)}
          >
            卸载
          </Button>
          <Popconfirm
            title="仅删除安装记录，不影响已运行的容器"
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
    <>
      <Table
        rowKey="id"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={rows}
        pagination={{
          current: page,
          pageSize,
          total,
          showSizeChanger: true,
          onChange: (p, ps) => {
            setPage(p);
            setPageSize(ps);
            load(p, ps);
          },
        }}
      />
      <InstalledDetailModal
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetail(null)}
      />
    </>
  );
}
