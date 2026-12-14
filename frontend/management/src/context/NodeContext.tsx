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
import { notification } from "antd";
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
      const list = res.items || [];
      setNodes(list);
      const active = getActiveNode();
      // 没有纳管任何子节点时「综合视图」没有意义：归位本机，
      // 由 NodeSwitcher 同步隐藏该选项（单机用户不该看到一个无效的汇总视图）。
      // 之前选中的具体节点也不存在了，一并复位，避免请求继续打到已删除的节点。
      if (list.length === 0) {
        if (active) {
          setActiveNode(null);
          setCurrent(null);
        }
        return;
      }
      // 当前选中的节点已被删除/改名：回退本机，避免所有资源请求打到不存在的节点
      if (
        active &&
        active.uuid !== ALL_NODES &&
        !list.some((item) => item.uuid === active.uuid)
      ) {
        setActiveNode(null);
        setCurrent(null);
      }
    } catch {
      // 未登录或后端不可用时静默降级：下拉为空，请求仍走本机。
      // 同时把当前节点归位本机——节点清单确认不了时，右侧连控件都不会显示，
      // 不能让用户停留在一个看不见、也切不回来的远端节点上。
      // 回退必须显式告知：之后资源页展示的是本机数据，用户不知情就是「静默错」
      //（见 @/api/client/node 头注）。登录/安装阶段本就无节点选择，不打扰。
      const wasActive = getActiveNode();
      setActiveNode(null);
      setCurrent(null);
      if (wasActive && wasActive.uuid !== ALL_NODES) {
        notification.warning({
          message: "节点清单不可用，已回退本机",
          description: `无法确认节点「${wasActive.name}」的状态，资源请求已回退到本机；恢复后可在右上角重新切换节点。`,
          placement: "topRight",
          duration: 8,
        });
      }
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
  // 回退同样必须显式告知：静默切回后资源页展示的是主控数据，用户会误以为
  // 还在操作该节点 —— 这是「静默错」里危害最大的一种（改动落到别的机器上）。
  useEffect(() => {
    const onReset = (event: Event) => {
      setCurrent(getActiveNode());
      const uuid = (event as CustomEvent<{ uuid?: string }>).detail?.uuid || "";
      const name = nodes.find((item) => item.uuid === uuid)?.name || uuid;
      notification.warning({
        message: "节点连接已失效，已回退本机",
        description: name
          ? `节点「${name}」的接入令牌已失效，资源请求已回退到本机；请到「节点管理」重新接入后再切换。`
          : "当前节点的接入令牌已失效，资源请求已回退到本机；请到「节点管理」重新接入后再切换。",
        placement: "topRight",
        duration: 8,
      });
    };
    window.addEventListener(ACTIVE_NODE_RESET_EVENT, onReset);
    return () => window.removeEventListener(ACTIVE_NODE_RESET_EVENT, onReset);
  }, [nodes]);

  const switchNode = useCallback(
    (uuid: string) => {
      if (uuid === ALL_NODES) {
        // 未纳管子节点时综合视图等同于本机：直接归位，不保留一个假的多节点视图
        if (nodes.length === 0) {
          setActiveNode(null);
          setCurrent(null);
          return;
        }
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
