/** 实例管理标签页：分页列表 + 创建/编辑/删除/同步 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Button, Form, Table, message } from "antd";
import { DesktopOutlined } from "@ant-design/icons";
import {
  createDatabaseTerminalTicket,
  deleteDatabase,
  listDatabases,
  syncDatabaseList,
} from "@/api/database";
import type { DatabaseView, DatabaseType } from "@/types/database/response";
import InstanceFormModal, {
  type InstanceFormModalRef,
} from "./InstanceFormModal";
import HostServicePanel from "./HostServicePanel";
import InstanceFilterBar from "./InstanceFilterBar";
import { buildInstanceColumns } from "./InstanceColumns";
import TerminalSessionsDrawer from "./terminal/TerminalSessionsDrawer";

export default function InstancesTab() {
  const [rows, setRows] = useState<DatabaseView[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [type, setType] = useState<string | undefined>();
  const [from, setFrom] = useState<string | undefined>();
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(10);
  const [syncingUuid, setSyncingUuid] = useState<string | null>(null);
  // 终端发起中（票据签发是同步请求，给出按钮级 loading 避免连点）
  const [connTerminalUuid, setConnTerminalUuid] = useState<string | null>(null);
  const [sessionsOpen, setSessionsOpen] = useState(false);
  // 弹窗句柄用 ref 持有：回调 ref 每次渲染传入新函数会导致句柄被反复重置
  const formRef = useRef<InstanceFormModalRef | null>(null);
  // 实例弹窗的表单实例由页面创建并传入（规范：Form 弹窗不自建 form）
  const [instanceForm] = Form.useForm();
  // 「库/账号/状态」等标签页需要实例才有内容：此处显式给出引导文案，
  // 避免空数据被误判成页面异常
  const showEmptyHint = !loading && rows.length === 0;

  const load = useCallback(async () => {
    setLoading(true);
    console.info("[GoPanel][Database] 加载实例列表", {
      keyword,
      type,
      from,
      page,
      size,
    });
    try {
      const data = await listDatabases({ keyword, type, from, page, size });
      console.info("[GoPanel][Database] 实例列表加载完成", {
        total: data.total,
        rows: data.list.length,
      });
      setRows(data.list);
      setTotal(data.total);
    } catch (err) {
      message.error(reportError(err, "加载实例失败"));
    } finally {
      setLoading(false);
    }
  }, [keyword, type, from, page, size]);

  useEffect(() => {
    load();
  }, [load]);

  const del = async (row: DatabaseView, force: boolean) => {
    try {
      await deleteDatabase(row.uuid, force);
      message.success("删除成功");
      if (rows.length === 1 && page > 1) setPage(page - 1);
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  /** 数据库终端：签发一次性票据后在新标签页打开全屏终端（凭据自动登录） */
  const openTerminal = async (row: DatabaseView) => {
    setConnTerminalUuid(row.uuid);
    try {
      const ticket = await createDatabaseTerminalTicket(row.uuid);
      const base = import.meta.env.BASE_URL || "/";
      const query = [
        `ticket=${encodeURIComponent(ticket.ticket)}`,
        `name=${encodeURIComponent(ticket.name)}`,
        `type=${encodeURIComponent(ticket.type)}`,
        ticket.cli ? `cli=${encodeURIComponent(ticket.cli)}` : "",
      ]
        .filter(Boolean)
        .join("&");
      const url = `${location.origin}${base}#/database/terminal/${encodeURIComponent(row.uuid)}?${query}`;
      window.open(url, "_blank", "noopener");
    } catch (err) {
      message.error(reportError(err, "发起终端失败"));
    } finally {
      setConnTerminalUuid(null);
    }
  };

  const sync = async (row: DatabaseView) => {
    setSyncingUuid(row.uuid);
    try {
      await syncDatabaseList(row.type as DatabaseType, row.uuid);
      message.success("同步完成，已合并实例内数据库记录");
    } catch (err) {
      message.error(reportError(err, "同步失败"));
    } finally {
      setSyncingUuid(null);
    }
  };

  const columns = buildInstanceColumns({
    syncingUuid,
    connTerminalUuid,
    onSync: sync,
    onTerminal: openTerminal,
    onEdit: (r) => formRef.current?.open(r),
    onDelete: (r) => del(r, false),
  });

  return (
    <div>
      <InstanceFilterBar
        type={type}
        from={from}
        onKeyword={(v) => {
          setKeyword(v);
          setPage(1);
        }}
        onType={(v) => {
          setType(v);
          setPage(1);
        }}
        onFrom={(v) => {
          setFrom(v);
          setPage(1);
        }}
        onRefresh={load}
        onCreate={() => formRef.current?.open()}
      />
      <div style={{ marginBottom: 12, display: "flex", gap: 8 }}>
        <HostServicePanel onAdopted={load} />
        <Button
          icon={<DesktopOutlined />}
          onClick={() => setSessionsOpen(true)}
        >
          终端会话
        </Button>
      </div>
      {showEmptyHint && (
        <div style={{ marginBottom: 12 }}>
          <Alert
            type="info"
            showIcon
            message="暂无数据库实例"
            description="先新建一个实例（本机容器或远程连接），再在「MySQL / PostgreSQL / Redis / MongoDB」标签页里管理库、账号与状态。"
          />
        </div>
      )}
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
      <InstanceFormModal ref={formRef} form={instanceForm} onSaved={load} />
      <TerminalSessionsDrawer
        open={sessionsOpen}
        onClose={() => setSessionsOpen(false)}
      />
    </div>
  );
}
