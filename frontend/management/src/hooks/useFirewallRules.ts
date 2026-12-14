/**
 * 防火墙访问规则数据逻辑：分页 / 筛选 / 多节点综合视图 / 删除
 *
 * 分页口径：
 *   - 单节点：后端分页（page/size），筛选与分页都由接口完成；
 *   - 综合视图：后端分页跨节点没有意义，改为各节点以 size=-1 拉全量，
 *     合并后按节点筛选、按页切片（与 useProxy 的跨节点模式一致）。
 *
 * Docker 自动规则由接口在分页前剔除（exclude_docker=true），剔除条数
 * 由响应带回 —— 先分页后过滤会让每页名额被 Docker 规则占掉、total 失真。
 */
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  deleteFirewallRule,
  deleteFirewallRuleAt,
  getFirewallRules,
} from "@/api/firewall";
import { useNode } from "@/context/NodeContext";
import type { FirewallRule } from "@/types/firewall/response";
import { reportError } from "@/utils/error";
import {
  EMPTY_RULE_FILTERS,
  fetchNodeRules,
  filterByNode,
  ruleParams,
  type NodeRules,
  type RuleFilterValues,
} from "./firewallRules";

interface Options {
  /** 本机防火墙实现（综合视图下仅用于本机节点，远端节点自探测） */
  backend: string;
  /** 当前实现是否支持规则管理（单节点模式下为假则不请求） */
  disabled?: boolean;
}

export function useFirewallRules({ backend, disabled }: Options) {
  const { nodes, isAll, current } = useNode();
  // 单节点模式下切换节点要重新拉取（URL 前缀由拦截器按当前节点补）
  const nodeKey = current?.uuid ?? "";
  const [rows, setRows] = useState<FirewallRule[]>([]);
  /** 综合视图下的全量合并结果（节点筛选与前端分页都基于它） */
  const [allRows, setAllRows] = useState<FirewallRule[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [dockerFiltered, setDockerFiltered] = useState(0);
  const [failedNodes, setFailedNodes] = useState(0);
  const [filters, setFilters] = useState<RuleFilterValues>(EMPTY_RULE_FILTERS);
  /** 综合视图的节点筛选项（undefined = 全部节点，'' = 本机） */
  const [nodeFilter, setNodeFilter] = useState<string | undefined>();

  /**
   * 加载列表；返回「当前筛选条件下的总条数」。
   * 综合视图返回值用于删除后判断是否停在空页。
   */
  const load = useCallback(
    async (
      p = page,
      ps = pageSize,
      f = filters,
      nf = nodeFilter,
    ): Promise<number> => {
      if (disabled) {
        setRows([]);
        setTotal(0);
        setAllRows([]);
        setDockerFiltered(0);
        setFailedNodes(0);
        return 0;
      }
      setLoading(true);
      try {
        if (isAll) {
          // 综合视图：主节点（本机）+ 各受管节点并行拉取后合并
          const results = await Promise.all([
            fetchNodeRules("", "主节点", f, backend),
            ...nodes.map((node) =>
              fetchNodeRules(node.uuid, node.name, f, backend),
            ),
          ]);
          const merged = results.flatMap((item: NodeRules) => item.items);
          setAllRows(merged);
          setDockerFiltered(
            results.reduce((sum, item) => sum + item.docker, 0),
          );
          setFailedNodes(results.filter((item) => item.failed).length);
          return filterByNode(merged, nf).length;
        }
        const res = await getFirewallRules({
          ...ruleParams(f),
          backend: backend || undefined,
          page: p,
          size: ps,
          exclude_docker: true,
        });
        setAllRows([]);
        setFailedNodes(0);
        setRows(res.items || []);
        setTotal(res.total || 0);
        setDockerFiltered(res.docker_filtered || 0);
        return res.total || 0;
      } catch (err) {
        message.error(reportError(err, "加载防火墙规则失败"));
        return 0;
      } finally {
        setLoading(false);
      }
    },
    [backend, disabled, filters, isAll, nodeFilter, nodes, page, pageSize],
  );

  // 综合视图：先按节点筛选，再按页切片（后端分页在跨节点场景下没有意义）
  useEffect(() => {
    if (!isAll) return;
    const filtered = filterByNode(allRows, nodeFilter);
    const start = (page - 1) * pageSize;
    setRows(filtered.slice(start, start + pageSize));
    setTotal(filtered.length);
  }, [allRows, nodeFilter, page, pageSize, isAll]);

  // 切换综合视图 / 节点 / 后端实现 / 权限时重置筛选并从第一页重载。
  // nodes.length 参与依赖：节点清单异步到达后需要把新节点的规则纳入汇总。
  useEffect(() => {
    setFilters(EMPTY_RULE_FILTERS);
    setPage(1);
    void load(1, pageSize, EMPTY_RULE_FILTERS, nodeFilter);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isAll, nodeKey, backend, disabled, nodes.length]);

  /** 更新筛选条件；query=true 时立即按新条件从第一页查询 */
  const changeFilters = useCallback(
    (patch: Partial<RuleFilterValues>, query = true) => {
      const next = { ...filters, ...patch };
      setFilters(next);
      if (query) {
        setPage(1);
        void load(1, pageSize, next, nodeFilter);
      }
    },
    [filters, load, nodeFilter, pageSize],
  );

  const search = useCallback(() => {
    setPage(1);
    void load(1, pageSize, filters, nodeFilter);
  }, [filters, load, nodeFilter, pageSize]);

  const reset = useCallback(() => {
    setFilters(EMPTY_RULE_FILTERS);
    setPage(1);
    void load(1, pageSize, EMPTY_RULE_FILTERS, nodeFilter);
  }, [load, nodeFilter, pageSize]);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      // 综合视图的分页由上面的切片 effect 处理，无需再次请求
      if (!isAll) void load(p, ps, filters, nodeFilter);
    },
    [filters, isAll, load, nodeFilter],
  );

  /** 综合视图的节点筛选：回到第一页（切片 effect 会重算） */
  const changeNodeFilter = useCallback((value?: string) => {
    setNodeFilter(value);
    setPage(1);
  }, []);

  /** 重载当前页；若数据变少导致当前页超出末页，则回退到最后一页 */
  const reload = useCallback(async () => {
    const count = await load(page, pageSize, filters, nodeFilter);
    const pages = Math.max(1, Math.ceil(count / pageSize));
    if (page > pages) {
      setPage(pages);
      await load(pages, pageSize, filters, nodeFilter);
    }
  }, [filters, load, nodeFilter, page, pageSize]);

  /** 删除规则：综合视图下按该行所属节点执行 */
  const remove = useCallback(
    async (rule: FirewallRule) => {
      try {
        if (isAll) {
          await deleteFirewallRuleAt(rule.node_uuid || "", rule);
        } else {
          await deleteFirewallRule(rule);
        }
        message.success("规则已删除");
        await reload();
      } catch (err) {
        message.error(reportError(err, "删除规则失败"));
      }
    },
    [isAll, reload],
  );

  return {
    rows,
    loading,
    page,
    pageSize,
    total,
    filters,
    dockerFiltered,
    failedNodes,
    nodeFilter,
    changeFilters,
    search,
    reset,
    changePage,
    changeNodeFilter,
    reload,
    remove,
  };
}
