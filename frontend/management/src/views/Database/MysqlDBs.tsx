/** MySQL 数据库列表：分页 + 建库（可选建账号）/ 删库 / 同步 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Form, Input, Popconfirm, Space, Table, message } from "antd";
import { PlusOutlined, ReloadOutlined, SyncOutlined } from "@ant-design/icons";
import { deleteMysqlDB, listMysqlDBs } from "@/api/database_mysql";
import { syncDatabaseList } from "@/api/database";
import type { MysqlDBView } from "@/types/database/response_engines";
import BackupPanel from "./BackupPanel";
import MysqlDBCreateModal from "./MysqlDBCreateModal";

export default function MysqlDBs({
  instance,
  instanceName,
  onDataChanged,
}: {
  instance: string;
  instanceName: string;
  /** 建库（含同时建账号）成功后通知外层刷新账号列表 */
  onDataChanged?: () => void;
}) {
  const [rows, setRows] = useState<MysqlDBView[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(10);
  const [createOpen, setCreateOpen] = useState(false);
  // 建库弹窗的表单实例由页面创建并传入（规范：Form 弹窗不自建 form）
  const [createForm] = Form.useForm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await listMysqlDBs({
        instance_uuid: instance,
        keyword,
        page,
        size,
      });
      setRows(data.items);
      setTotal(data.total);
    } catch (err) {
      message.error(reportError(err, "加载数据库列表失败"));
    } finally {
      setLoading(false);
    }
  }, [instance, keyword, page, size]);

  useEffect(() => {
    setKeyword("");
    setPage(1);
  }, [instance]);

  useEffect(() => {
    load();
  }, [load]);

  const del = async (r: MysqlDBView) => {
    try {
      await deleteMysqlDB({
        uuid: r.uuid,
        instance_uuid: instance,
        name: r.name,
        force_delete: true,
      });
      message.success("删除成功");
      if (rows.length === 1 && page > 1) setPage(page - 1);
      load();
    } catch (err) {
      message.error(reportError(err, "删库失败"));
    }
  };

  const columns = [
    { title: "库名", dataIndex: "name", render: (v: string) => <b>{v}</b> },
    { title: "字符集", dataIndex: "format", width: 100 },
    { title: "排序规则", dataIndex: "collation", width: 130 },
    { title: "绑定账号", dataIndex: "username", width: 150 },
    { title: "可访问主机", dataIndex: "permission", width: 120 },
    { title: "描述", dataIndex: "description", ellipsis: true },
    {
      title: "操作",
      width: 110,
      render: (_: unknown, r: MysqlDBView) => (
        <Popconfirm
          title={`确认删除数据库 ${r.name}？`}
          description="将同步删除实例上的库及面板记录"
          onConfirm={() => del(r)}
        >
          <Button size="small" danger>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      <Space style={{ marginBottom: 12 }} wrap>
        <Input.Search
          allowClear
          placeholder="库名关键字"
          style={{ width: 240 }}
          onSearch={(v) => {
            setKeyword(v);
            setPage(1);
          }}
        />
        <Button
          icon={<SyncOutlined />}
          onClick={async () => {
            try {
              await syncDatabaseList("mysql", instance);
              message.success("同步完成");
              load();
            } catch (err) {
              message.error(reportError(err, "同步失败"));
            }
          }}
        >
          同步实例内数据库
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <BackupPanel type="mysql" uuid={instance} instanceName={instanceName} />
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setCreateOpen(true)}
        >
          新建数据库
        </Button>
      </Space>
      <Table
        rowKey="uuid"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        scroll={{ x: "max-content" }}
        pagination={{
          current: page,
          pageSize: size,
          total,
          showSizeChanger: true,
          onChange: (p, s) => {
            setPage(p);
            setSize(s);
          },
        }}
      />
      <MysqlDBCreateModal
        instance={instance}
        open={createOpen}
        form={createForm}
        onCancel={() => setCreateOpen(false)}
        onDone={() => {
          load();
          onDataChanged?.();
        }}
      />
    </div>
  );
}
