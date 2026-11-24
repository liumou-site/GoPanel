/**
 * 首页宿主数据上下文：环境信息（一次性拉取）+ 实时指标流（WS 推送）。
 *
 * 为什么需要上提：首页把「网络」卡挪到体检卡右侧后，网络卡与宿主资源面板
 * 不再是父子关系。若各自取数，会开出**两条 WebSocket + 两次 overview 请求**
 * （指标每秒一帧，连接与流量都翻倍）。这里把取数收敛成一份，HostPanel 与
 * NetworkCard 共用同一条连接，行为与改造前完全一致。
 *
 * 节点口径：
 *   - 综合视图（ALL_NODES）与本机都归一成空串（本机）；
 *   - 选中子节点时 env 显式带节点前缀；指标流由 useHostMetricsStream 内部
 *     按当前节点建立连接（远程节点 WS 失败自动降级 REST 轮询）。
 */
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ALL_NODES } from "@/api/client";
import { getHostOverview } from "@/api/system";
import { useNode } from "@/context/NodeContext";
import {
  useHostMetricsStream,
  type HostMetricsStreamStatus,
} from "@/hooks/useHostMetricsStream";
import type { HostEnvironment, HostMetrics } from "@/types/system/response";
import { reportError } from "@/utils/error";

/** 首页宿主数据共享契约（HostPanel 与网络卡共用一条 WS / 一次 overview） */
export interface HostDataValue {
  /** 环境信息（静态字段，进程内基本不变） */
  env: HostEnvironment | null;
  /** 环境信息采集时刻（Unix 毫秒）：给到时长的本地走秒做基准 */
  envSampledAt: number;
  /** 首次加载（阻塞骨架） */
  loading: boolean;
  /** 手动刷新中 */
  refreshing: boolean;
  /** 环境信息加载失败原因（空串表示正常） */
  error: string;
  /** 重新拉取环境信息 */
  reload: () => void;
  /** 最新指标快照 */
  metrics: HostMetrics | null;
  /** 指标流连接状态 */
  status: HostMetricsStreamStatus;
  /** 指标采集告警（非连接错误） */
  warnings: string[];
  /** WS 不可用时是否已降级为定期轮询 */
  degraded: boolean;
  /** 是否正在实时推送（status === "streaming"） */
  streaming: boolean;
  /** 手动重连指标流 */
  reconnect: () => void;
}

const HostDataContext = createContext<HostDataValue | undefined>(undefined);

export function HostDataProvider({ children }: { children: ReactNode }) {
  // 综合视图是前端虚拟节点，不能出现在 /node/<uuid>/ 路径里 → 归一成本机
  const { current } = useNode();
  const nodeUuid = current?.uuid === ALL_NODES ? "" : (current?.uuid ?? "");

  const [env, setEnv] = useState<HostEnvironment | null>(null);
  const [envSampledAt, setEnvSampledAt] = useState<number>(0);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string>("");

  const { metrics, status, warnings, degraded, reconnect } =
    useHostMetricsStream();

  const loadEnv = useCallback(async () => {
    setRefreshing(true);
    try {
      // 显式带节点前缀，不依赖全局改写，避免与指标流的节点口径分叉
      const overview = await getHostOverview(nodeUuid);
      setEnv(overview.environment);
      // 优先用指标采集时刻作基准（与环境时长同源），缺失时退回本地时刻
      setEnvSampledAt(overview.metrics?.collected_at || Date.now());
      setError("");
    } catch (e) {
      reportError(e, "加载宿主机运行信息");
      setError(e instanceof Error ? e.message : "加载宿主机信息失败");
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [nodeUuid]);

  useEffect(() => {
    void loadEnv();
  }, [loadEnv]);

  /** 对外暴露同步 void 版本，调用方（按钮 onClick）不必处理 Promise */
  const reload = useCallback(() => {
    void loadEnv();
  }, [loadEnv]);

  const value = useMemo<HostDataValue>(
    () => ({
      env,
      envSampledAt,
      loading,
      refreshing,
      error,
      reload,
      metrics,
      status,
      warnings,
      degraded,
      streaming: status === "streaming",
      reconnect,
    }),
    [
      env,
      envSampledAt,
      loading,
      refreshing,
      error,
      reload,
      metrics,
      status,
      warnings,
      degraded,
      reconnect,
    ],
  );

  return (
    <HostDataContext.Provider value={value}>
      {children}
    </HostDataContext.Provider>
  );
}

export function useHostData(): HostDataValue {
  const ctx = useContext(HostDataContext);
  if (!ctx) {
    throw new Error("useHostData 必须在 HostDataProvider 内使用");
  }
  return ctx;
}
