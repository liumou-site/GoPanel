/**
 * 节点上下文 — 当前受管节点 + 节点清单
 *
 * 「资源切换」的状态源：HeaderBar / 资源页提示条都从这里读当前节点，
 * 切换时同步写入 api 层（见 @/api/client/node），请求拦截器据此改写 URL。
 *
 * 容错：节点清单拉取失败（后端不可用）不阻断面板，只是下拉为空、当前节点回退本机；
 * 且只在「已完成安装 + 已持有令牌」后拉取——登录页/安装向导阶段发请求会 401，
 * 而拦截器对非登录路由的 401 会跳登录页，会把安装向导直接踢走。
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
import {
  ACTIVE_NODE_RESET_EVENT,
  ALL_NODES,
  getActiveNode,
  setActiveNode,
  type ActiveNode,
} from "@/api/client";
import { getHostNodeList } from "@/api/hostnode";
import { useAuth } from "@/context/AuthContext";
import type { HostNodeItem } from "@/types/host/response";

/** 本机节点的选择值（下拉里用它表示「本机」） */
export const LOCAL_NODE_KEY = "";

/** 综合视图的选择值（本机 + 所有受管节点，默认视图） */
export const ALL_NODES_KEY = ALL_NODES;

/** 综合视图的展示名 */
const ALL_NODES_NAME = "全部节点（综合）";

interface NodeContextType {
  /** 可选受管节点清单 */
  nodes: HostNodeItem[];
  /** 当前节点；null 表示本机 */
  current: ActiveNode | null;
  /** 是否处于本机（未切换）状态 */
  isLocal: boolean;
  /** 是否处于综合视图（全部节点） */
  isAll: boolean;
  /** 节点清单是否加载中 */
  loading: boolean;
  /** 重新拉取节点清单 */
  reload: () => Promise<void>;
  /** 切换节点：传空串回到本机 */
  switchNode: (uuid: string) => void;
}

const NodeContext = createContext<NodeContextType | undefined>(undefined);

export function NodeProvider({ children }: { children: ReactNode }) {
  const { token, installed, entryReady } = useAuth();
  const [nodes, setNodes] = useState<HostNodeItem[]>([]);
  // 默认进入综合视图：跨节点资源统一展示，需要写操作时再切到具体节点
  const [current, setCurrent] = useState<ActiveNode | null>(() => {
    const stored = getActiveNode();
    if (stored) return stored;
    const all: ActiveNode = { uuid: ALL_NODES, name: ALL_NODES_NAME };
    setActiveNode(all);
    return all;
  });
  const [loading, setLoading] = useState(false);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getHostNodeList({ page: 1, size: 200 });
      const list = res.list || [];
      setNodes(list);
      // 当前选中的节点已被删除/改名：回退本机，避免所有资源请求打到不存在的节点
      const active = getActiveNode();
      if (
        active &&
        active.uuid !== ALL_NODES &&
        !list.some((item) => item.uuid === active.uuid)
      ) {
        setActiveNode(null);
        setCurrent(null);
      }
    } catch {
      // 未登录或后端不可用时静默降级：下拉为空，请求仍走本机
    } finally {
      setLoading(false);
    }
  }, []);

  // 只在「已完成安装 + 已持有令牌」后拉取节点清单。
  // 登录页 / 安装向导阶段没有登录态，此时发请求会拿到 401，
  // 而拦截器对非登录路由的 401 会跳登录页 —— 会把安装向导直接踢走。
  useEffect(() => {
    if (!entryReady || !installed || !token) return;
    void reload();
  }, [entryReady, installed, token, reload]);

  // 节点反代 401（目标节点令牌失效/未接入）时拦截器广播复位事件：
  // 这里把当前节点归位本机，否则用户继续对着一个必然 401 的节点操作。
  useEffect(() => {
    const onReset = () => setCurrent(getActiveNode());
    window.addEventListener(ACTIVE_NODE_RESET_EVENT, onReset);
    return () => window.removeEventListener(ACTIVE_NODE_RESET_EVENT, onReset);
  }, []);

  const switchNode = useCallback(
    (uuid: string) => {
      if (uuid === ALL_NODES) {
        const all: ActiveNode = { uuid: ALL_NODES, name: ALL_NODES_NAME };
        setActiveNode(all);
        setCurrent(all);
        return;
      }
      if (!uuid) {
        setActiveNode(null);
        setCurrent(null);
        return;
      }
      const target = nodes.find((item) => item.uuid === uuid);
      const next: ActiveNode = { uuid, name: target?.name || uuid };
      setActiveNode(next);
      setCurrent(next);
    },
    [nodes],
  );

  const value = useMemo<NodeContextType>(
    () => ({
      nodes,
      current,
      isLocal: !current,
      isAll: current?.uuid === ALL_NODES,
      loading,
      reload,
      switchNode,
    }),
    [nodes, current, loading, reload, switchNode],
  );

  return <NodeContext.Provider value={value}>{children}</NodeContext.Provider>;
}

export function useNode(): NodeContextType {
  const ctx = useContext(NodeContext);
  if (!ctx) {
    throw new Error("useNode 必须在 NodeProvider 内使用");
  }
  return ctx;
}
