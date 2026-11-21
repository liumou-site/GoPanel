/** 数据库监控：按实例展示运行指标（不区分本机/宿主机/远程，指标随实际数据库类型变化） */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Alert,
  Button,
  Empty,
  Input,
  Select,
  Space,
  Spin,
  Switch,
  message,
} from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import dayjs from "dayjs";
import { listDatabaseMonitor } from "@/api/database";
import { useNode } from "@/context/NodeContext";
import { reportError } from "@/utils/error";
import type { DatabaseMonitor } from "@/types/database/response";
import { MonitorCard } from "./MonitorCard";
import { MonitorDetailModal } from "./MonitorDetailModal";
import {
  AUTO_REFRESH_MS,
  KIND_OPTIONS,
  filterMonitorRows,
  loadAllNodes,
  monitorStats,
  type AggregatedResult,
} from "./monitorUtils";

export default function MonitorTab() {
  const { nodes, isAll } = useNode();
  const [rows, setRows] = useState<DatabaseMonitor[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [auto, setAuto] = useState(true);
  const [keyword, setKeyword] = useState("");
  const [kind, setKind] = useState<string>("all");
  const [updatedAt, setUpdatedAt] = useState(0);
  // 详情弹窗：点击卡片查看该实例的完整指标（随数据库类型分组）
  const [detail, setDetail] = useState<DatabaseMonitor | null>(null);
  // 请求序号：自动刷新与手动刷新并发时，只采用最后一次请求的结果，避免旧数据回跳
  const seq = useRef(0);
  // 根节点：切到其它 Tab 时本组件仍挂载但不可见，自动刷新据此暂停
  const rootRef = useRef<HTMLDivElement>(null);

  const load = useCallback(
    async (silent = false) => {
      const id = ++seq.current;
      if (!silent) setLoading(true);
      try {
        const list: AggregatedResult = isAll
          ? await loadAllNodes(nodes)
          : { rows: await listDatabaseMonitor(), failed: "" };
        if (id !== seq.current) return;
        setRows(list.rows);
        setUpdatedAt(Date.now());
        setError(list.failed);
        if (!silent && list.failed) message.warning(list.failed);
      } catch (err) {
        if (id !== seq.current) return;
        const text = reportError(err, "加载数据库监控失败");
        setError(text);
        if (!silent) message.error(text);
      } finally {
        if (id === seq.current) setLoading(false);
      }
    },
    [isAll, nodes],
  );

  useEffect(() => {
    load();
  }, [load]);

  // 自动刷新：页面不可见（浏览器切后台）或当前 Tab 不可见（切到别的 Tab）时跳过
  useEffect(() => {
    if (!auto) return;
    const timer = window.setInterval(() => {
      const el = rootRef.current;
      if (!el || el.offsetParent === null || document.hidden) return;
      load(true);
    }, AUTO_REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [auto, load]);

  const filtered = useMemo(
    () => filterMonitorRows(rows, keyword, kind),
    [rows, keyword, kind],
  );
  const stats = useMemo(() => monitorStats(rows), [rows]);

  return (
    <div ref={rootRef}>
      <div className="db-monitor-toolbar">
        <Space wrap>
          <Input
            allowClear
            prefix={<SearchOutlined />}
            placeholder={
              isAll
                ? "搜索实例名称 / 地址 / 版本 / 节点"
                : "搜索实例名称 / 地址 / 版本"
            }
            style={{ width: 260 }}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
          <Select
            style={{ width: 180 }}
            value={kind}
            onChange={setKind}
            options={KIND_OPTIONS}
          />
          <Button
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => load()}
          >
            刷新
          </Button>
          <Space size={6}>
            <Switch size="small" checked={auto} onChange={setAuto} />
            <span className="db-monitor-hint">
              自动刷新 15 秒{isAll ? `（汇总 ${nodes.length + 1} 台节点）` : ""}
            </span>
          </Space>
          {updatedAt > 0 && (
            <span className="db-monitor-hint">
              更新于 {dayjs(updatedAt).format("HH:mm:ss")}
            </span>
          )}
        </Space>
        <Space size={12} className="db-monitor-summary">
          {isAll && <span>节点 {nodes.length + 1}</span>}
          <span>实例 {stats.total}</span>
          <span className="db-monitor-online">在线 {stats.online}</span>
          {stats.offline > 0 && (
            <span className="db-monitor-offline-count">
              离线 {stats.offline}
            </span>
          )}
        </Space>
      </div>

      {error && (
        <Alert
          type={rows.length > 0 ? "warning" : "error"}
          showIcon
          style={{ marginBottom: 12 }}
          title={rows.length > 0 ? "部分数据可能不是最新" : "监控采集失败"}
          description={error}
        />
      )}

      {loading && rows.length === 0 ? (
        <div className="db-monitor-loading">
          <Spin />
        </div>
      ) : filtered.length === 0 ? (
        <Empty
          style={{ padding: "48px 0" }}
          description={
            rows.length === 0
              ? error
                ? "暂无可用的监控数据"
                : isAll
                  ? "所有节点都还没有数据库实例，先切到对应节点添加"
                  : "还没有数据库实例，先到「实例管理」添加"
              : "没有匹配的实例，试试调整搜索或类型筛选"
          }
        />
      ) : (
        <div className="db-monitor-grid">
          {filtered.map((row) => (
            <MonitorCard
              key={`${row.node_uuid || "local"}-${row.uuid}`}
              row={row}
              onDetail={setDetail}
            />
          ))}
        </div>
      )}

      <MonitorDetailModal row={detail} onClose={() => setDetail(null)} />
    </div>
  );
}
