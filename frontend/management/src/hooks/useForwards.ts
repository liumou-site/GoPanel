/**
 * 端口转发数据逻辑：引擎状态 / 分页 / 多节点综合视图 / 启停与删除
 *
 * 分页口径与 useFirewallRules 一致：单节点走接口分页，综合视图各节点
 * 以 size=-1 拉全量后合并，按节点筛选再前端切片。
 * 启停 / 删除按行所属节点执行（综合视图无需先切节点）。
 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { message } from "antd";
import {
  deletePortForward,
  deletePortForwardAt,
  getForwardStatus,
  getPortForwards,
  getPortForwardsAt,
  operatePortForward,
  operatePortForwardAt,
} from "@/api/firewall";
import { useNode } from "@/context/NodeContext";
import type { ForwardStatus, PortForward } from "@/types/firewall/response";
import { reportError } from "@/utils/error";

/** 单节点聚合结果 */
interface NodeForwards {
  /** 转发规则（已回填所属节点） */
  items: PortForward[];
  /** 该节点是否拉取失败 */
  failed: boolean;
}

export function useForwards() {
  const { nodes, isAll, current } = useNode();
  // 单节点模式下切换节点要重新拉取（URL 前缀由拦截器按当前节点补）
  const nodeKey = current?.uuid ?? "";
  const [rows, setRows] = useState<PortForward[]>([]);
  /** 综合视图下的全量合并结果 */
  const [allRows, setAllRows] = useState<PortForward[]>([]);
  /** 引擎状态：综合视图与主节点（本机）、单节点与当前节点一致（拦截器负责补前缀） */
  const [status, setStatus] = useState<ForwardStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [failedNodes, setFailedNodes] = useState(0);
  /** 综合视图的节点筛选项（undefined = 全部节点，'' = 本机） */
  const [nodeFilter, setNodeFilter] = useState<string | undefined>();

  /** 拉取单个节点的转发规则（失败降级为空并标记） */
  const loadNode = useCallback(
    async (uuid: string, name: string): Promise<NodeForwards> => {
      try {
        const res = await getPortForwardsAt(uuid, { page: 1, size: -1 });
        return {
          items: (res.items || []).map((item) => ({
            ...item,
            node_uuid: uuid,
            node_name: name,
          })),
          failed: false,
        };
      } catch {
        return { items: [], failed: true };
      }
    },
    [],
  );

  /**
   * 加载列表；返回当前条件下的总条数（删除后判断是否停在空页）。
   * silent=true 用于后台定时刷新：不显示 loading、失败不弹提示，避免周期打扰。
   */
  const load = useCallback(
    async (
      p = page,
      ps = pageSize,
      nf = nodeFilter,
      silent = false,
    ): Promise<number> => {
      if (!silent) setLoading(true);
      try {
        if (isAll) {
          const results = await Promise.all([
            // 综合视图下：本机即主节点，纳入汇总时标注为「主节点」
            loadNode("", "主节点"),
            ...nodes.map((node) => loadNode(node.uuid, node.name)),
          ]);
          const merged = results.flatMap((item) => item.items);
          setAllRows(merged);
          setFailedNodes(results.filter((item) => item.failed).length);
          const filtered = nf
            ? merged.filter((row) => (row.node_uuid || "") === nf)
            : merged;
          return filtered.length;
        }
        const res = await getPortForwards({ page: p, size: ps });
        setAllRows([]);
        setFailedNodes(0);
        setRows(res.items || []);
        setTotal(res.total || 0);
        return res.total || 0;
      } catch (err) {
        if (!silent) {
          message.error(reportError(err, "加载端口转发失败"));
        }
        return 0;
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [isAll, loadNode, nodeFilter, nodes, page, pageSize],
  );

  /** 刷新引擎状态（综合视图下即为主节点状态） */
  const loadStatus = useCallback(async () => {
    try {
      const res = await getForwardStatus();
      setStatus(res.status);
    } catch {
      setStatus(null);
    }
  }, []);

  // 综合视图：先按节点筛选，再按页切片
  useEffect(() => {
    if (!isAll) return;
    const filtered = nodeFilter
      ? allRows.filter((row) => (row.node_uuid || "") === nodeFilter)
      : allRows;
    const start = (page - 1) * pageSize;
    setRows(filtered.slice(start, start + pageSize));
    setTotal(filtered.length);
  }, [allRows, nodeFilter, page, pageSize, isAll]);

  // 切换视图 / 节点时重置分页并从第一页重载。
  // nodes.length 参与依赖：节点清单异步到达后需要把新节点的规则纳入汇总。
  useEffect(() => {
    setPage(1);
    void load(1, pageSize, nodeFilter);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isAll, nodeKey, nodes.length]);

  // 引擎状态跟随视图 / 节点切换（单节点模式下拦截器会把请求指向当前节点）
  useEffect(() => {
    void loadStatus();
  }, [isAll, nodeKey, loadStatus]);

  // 后台定时检测（服务端 30 秒一轮）：列表静默重取，让「源端口状态」自动跟上，
  // 用户不必手动点刷新。失败静默忽略——网络抖动不值得每半分钟弹一次错误。
  useEffect(() => {
    const timer = setInterval(() => {
      void load(page, pageSize, nodeFilter, true);
    }, 30000);
    return () => clearInterval(timer);
  }, [load, nodeFilter, page, pageSize]);

  const refresh = useCallback(async () => {
    await Promise.all([load(page, pageSize, nodeFilter), loadStatus()]);
  }, [load, loadStatus, nodeFilter, page, pageSize]);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      if (!isAll) void load(p, ps, nodeFilter);
    },
    [isAll, load, nodeFilter],
  );

  /** 综合视图的节点筛选：回到第一页 */
  const changeNodeFilter = useCallback((value?: string) => {
    setNodeFilter(value);
    setPage(1);
  }, []);

  /** 重载当前页；数据变少时回退到最后一页，避免停在空页 */
  const reload = useCallback(async () => {
    const count = await load(page, pageSize, nodeFilter);
    const pages = Math.max(1, Math.ceil(count / pageSize));
    if (page > pages) {
      setPage(pages);
      await load(pages, pageSize, nodeFilter);
    }
    await loadStatus();
  }, [load, loadStatus, nodeFilter, page, pageSize]);

  /** 删除转发规则：综合视图下按该行所属节点执行 */
  const remove = useCallback(
    async (record: PortForward) => {
      try {
        if (isAll) {
          await deletePortForwardAt(record.node_uuid || "", record.id);
        } else {
          await deletePortForward(record.id);
        }
        message.success("转发规则已删除");
        await reload();
      } catch (err) {
        message.error(reportError(err, "删除转发规则失败"));
      }
    },
    [isAll, reload],
  );

  /** 启停转发规则：停用即让出源端口，存档保留 */
  const operate = useCallback(
    async (record: PortForward, checked: boolean) => {
      const action = checked ? "start" : "stop";
      try {
        if (isAll) {
          await operatePortForwardAt(record.node_uuid || "", record.id, action);
        } else {
          await operatePortForward(record.id, action);
        }
        message.success(checked ? "转发规则已启动" : "转发规则已停止");
        await reload();
      } catch (err) {
        message.error(reportError(err, checked ? "启动失败" : "停止失败"));
      }
    },
    [isAll, reload],
  );

  /** 启动异常的规则（综合视图看全量合并结果，单节点看当前页） */
  const errorRows = useMemo(() => {
    const source = isAll ? allRows : rows;
    return source.filter((row) => row.status === "error");
  }, [allRows, isAll, rows]);

  return {
    rows,
    status,
    loading,
    page,
    pageSize,
    total,
    failedNodes,
    nodeFilter,
    errorRows,
    changePage,
    changeNodeFilter,
    refresh,
    reload,
    remove,
    operate,
  };
}
