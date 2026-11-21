/** 数据库监控的纯逻辑：类型元信息、跨节点聚合、筛选与统计 */
import { listDatabaseMonitorAt } from "@/api/database";
import type {
  DatabaseMonitor,
  DatabaseType,
  MonitorMetric,
} from "@/types/database/response";
import type { HostNodeItem } from "@/types/host/response";

/** 各数据库类型的展示名与标签色（原始类型取值，mariadb/valkey 单独区分） */
export const TYPE_META: Record<DatabaseType, { label: string; color: string }> =
  {
    mysql: { label: "MySQL", color: "blue" },
    mariadb: { label: "MariaDB", color: "geekblue" },
    postgresql: { label: "PostgreSQL", color: "cyan" },
    redis: { label: "Redis", color: "red" },
    valkey: { label: "Valkey", color: "volcano" },
    mongodb: { label: "MongoDB", color: "green" },
  };

/** 类型筛选：按归一化类型聚组，与后端 kind 对齐 */
export const KIND_OPTIONS = [
  { value: "all", label: "全部类型" },
  { value: "mysql", label: "MySQL / MariaDB" },
  { value: "postgresql", label: "PostgreSQL" },
  { value: "redis", label: "Redis / Valkey" },
  { value: "mongodb", label: "MongoDB" },
];

/** 自动刷新间隔（毫秒） */
export const AUTO_REFRESH_MS = 15000;

/** 综合视图的聚合结果：合并后的实例 + 采集失败节点说明 */
export interface AggregatedResult {
  rows: DatabaseMonitor[];
  failed: string;
}

/**
 * 综合视图：本机 + 各受管节点并行采集后合并。
 *
 * 单节点失败只记入 failed（不影响其余节点），实例行带上所属节点，
 * 卡片据此标注来源——监控只读，所以跨节点查看不需要先切节点。
 */
export async function loadAllNodes(
  nodes: HostNodeItem[],
): Promise<AggregatedResult> {
  const targets = [
    { uuid: "", name: "主节点" },
    ...nodes.map((node) => ({ uuid: node.uuid, name: node.name })),
  ];
  const settled = await Promise.allSettled(
    targets.map((target) => listDatabaseMonitorAt(target.uuid)),
  );
  const rows: DatabaseMonitor[] = [];
  const failed: string[] = [];
  settled.forEach((result, index) => {
    const target = targets[index];
    if (result.status === "rejected") {
      failed.push(target.name);
      return;
    }
    for (const row of result.value) {
      rows.push({ ...row, node_uuid: target.uuid, node_name: target.name });
    }
  });
  return {
    rows,
    failed: failed.length > 0 ? `以下节点采集失败：${failed.join("、")}` : "",
  };
}

/** 按关键字（名称 / 地址 / 版本 / 来源节点）与类型筛选实例 */
export function filterMonitorRows(
  rows: DatabaseMonitor[],
  keyword: string,
  kind: string,
): DatabaseMonitor[] {
  const kw = keyword.trim().toLowerCase();
  return rows.filter((row) => {
    if (kind !== "all" && row.kind !== kind) return false;
    if (!kw) return true;
    return (
      row.name.toLowerCase().includes(kw) ||
      row.target.toLowerCase().includes(kw) ||
      row.version.toLowerCase().includes(kw) ||
      (row.node_name || "").toLowerCase().includes(kw)
    );
  });
}

/** 汇总实例在线/离线数量 */
export function monitorStats(rows: DatabaseMonitor[]) {
  const online = rows.filter((row) => row.online).length;
  return { total: rows.length, online, offline: rows.length - online };
}

/**
 * 各归一化类型的「主要指标」键：卡片列表页只展示这几条（连接与容量/命中率/
 * 吞吐），完整指标进详情弹窗。键与后端指标键稳定对应（见
 * service/database/monitor_*.go 的 metric(key, ...)），换键需两侧同步。
 */
const PRIMARY_METRICS: Record<string, string[]> = {
  mysql: ["connections", "connection_usage", "qps", "buffer_hit_rate"],
  postgresql: ["connections", "connection_usage", "tps", "cache_hit_rate"],
  redis: ["connections", "used_memory", "keyspace_hit_rate", "ops_per_sec"],
  mongodb: ["connections", "resident_memory", "op_query", "op_command"],
};

/** 未收录类型的主要指标兜底：取第一个分组的前 4 条（概览组基本都是主指标） */
const PRIMARY_FALLBACK_COUNT = 4;

/**
 * 提取实例的主要指标：按 PRIMARY_METRICS 的键序从分组里取值，
 * 类型未收录时回退第一个分组的前几条。供列表卡片紧凑展示；
 * 完整指标仍以 groups 为准（详情弹窗渲染）。
 */
export function primaryMetrics(row: DatabaseMonitor): MonitorMetric[] {
  const keys = PRIMARY_METRICS[row.kind];
  const all = row.groups.flatMap((group) => group.metrics);
  if (keys) {
    return keys
      .map((key) => all.find((m) => m.key === key))
      .filter((m): m is MonitorMetric => !!m);
  }
  return all.slice(0, PRIMARY_FALLBACK_COUNT);
}
