/**
 * 反向代理数据逻辑：列表 / 分页 / 搜索筛选 / 增删改
 *
 * 综合视图（isAll）下没有「当前节点」这一概念：主节点（本机）与所有受管
 * 节点的网站并行拉取后合并，前端按节点筛选、按页切片；写操作必须先切到具体节点。
 */

import { useCallback, useEffect, useRef, useState } from "react";
import { message } from "antd";
import {
  addProxy,
  deleteProxy,
  editProxy,
  getProxyDetail,
  getProxyList,
  getProxyListAt,
  toggleProxySite,
} from "@/api/proxy";
import { useNode } from "@/context/NodeContext";
import type { ProxyFormData } from "@/types/manager/network/request";
import type {
  ProxyDetailResult,
  ProxyItem,
} from "@/types/manager/network/proxy";
import { reportError } from "@/utils/error";

/** 列表筛选条件（名称/域名模糊匹配，类型/状态/落盘服务精确匹配） */
interface ProxyFilters {
  name: string; /** 代理名称模糊搜索关键字 */
  type?: string; /** 代理类型精确筛选（可选） */
  status?: string; /** 运行状态精确筛选（可选） */
  domain: string; /** 域名模糊搜索关键字 */
  target?: string; /** 落盘目标键精确筛选（如 caddy@native，可选） */
}

const emptyFilters: ProxyFilters = {
  name: "",
  type: undefined,
  status: undefined,
  domain: "",
  target: undefined,
};

/** 综合视图下每个节点单页拉取条数（后端分页在跨节点场景下没有意义，前端合并后再切片） */
const NODE_PAGE_SIZE = 200;
/** 综合视图下单节点最多翻页数：防止误配成超大站点列表时把浏览器拖死 */
const NODE_MAX_PAGES = 5;

/** fetchNodeRows 拉取单个节点的全部站点（自动翻页，超过上限时标记截断）。 */
async function fetchNodeRows(
  uuid: string,
  params: Record<string, unknown>,
): Promise<{ rows: ProxyItem[]; truncated: boolean }> {
  const rows: ProxyItem[] = [];
  let total = 0;
  for (let page = 1; page <= NODE_MAX_PAGES; page++) {
    const res = await getProxyListAt(uuid, {
      ...params,
      page,
      size: NODE_PAGE_SIZE,
    });
    const list = res.items || [];
    rows.push(...list);
    total = res.total || rows.length;
    if (rows.length >= total || list.length === 0) break;
  }
  return { rows, truncated: rows.length < total };
}

export function useProxy() {
  const { nodes, isAll } = useNode();
  const [data, setData] = useState<ProxyItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [filters, setFilters] = useState<ProxyFilters>(emptyFilters);
  /** 综合视图下的全量合并结果（按节点筛选与前端分页都基于它） */
  const [allRows, setAllRows] = useState<ProxyItem[]>([]);
  /** 综合视图的节点筛选项（空=全部节点） */
  const [nodeFilter, setNodeFilter] = useState<string | undefined>();
  /** 截断提示只弹一次（每次刷新都弹会打扰正常操作） */
  const truncatedWarned = useRef(false);

  const load = useCallback(
    async (p = page, ps = pageSize, f = filters) => {
      setLoading(true);
      try {
        const params = {
          like_name: f.name || undefined,
          type: f.type,
          status: f.status,
          like_domain: f.domain || undefined,
          deploy_target: f.target,
        };
        if (isAll) {
          // 综合视图：本机 + 各受管节点并行拉取后合并；单节点失败不影响整体
          const [local, ...remotes] = await Promise.all([
            fetchNodeRows(``, params),
            ...nodes.map(async (node) => {
              try {
                const res = await fetchNodeRows(node.uuid, params);
                return {
                  ...res,
                  rows: res.rows.map((item) => ({
                    ...item,
                    node_uuid: node.uuid,
                    node_name: node.name,
                  })),
                };
              } catch {
                return { rows: [] as ProxyItem[], truncated: false };
              }
            }),
          ]);
          const merged = [
            // 综合视图下：本机即主节点，「主节点」行与各子节点行并列展示
            ...local.rows.map((item) => ({
              ...item,
              node_uuid: ``,
              node_name: "主节点",
            })),
            ...remotes.flatMap((item) => item.rows),
          ];
          setAllRows(merged);
          if (!local.truncated && remotes.every((item) => !item.truncated)) {
            return;
          }
          // 单节点超过翻页上限：明确提示，避免把「看到的就是全部」当成事实
          // （只在首次触达上限时提示一次，避免每次刷新都弹）
          if (!truncatedWarned.current) {
            truncatedWarned.current = true;
            message.warning(
              `部分节点的站点数量超过 ${NODE_PAGE_SIZE * NODE_MAX_PAGES} 条，列表已截断`,
            );
          }
          return;
        }
        const res = await getProxyList({ ...params, page: p, size: ps });
        setAllRows([]);
        setData(res.items || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, filters, isAll, nodes],
  );

  // 综合视图：先按节点筛选，再按页切片（后端分页在跨节点场景下没有意义）
  useEffect(() => {
    if (!isAll) return;
    const filtered = nodeFilter
      ? allRows.filter((row) => (row.node_uuid || ``) === nodeFilter)
      : allRows;
    const start = (page - 1) * pageSize;
    setData(filtered.slice(start, start + pageSize));
    setTotal(filtered.length);
  }, [allRows, nodeFilter, page, pageSize, isAll]);

  useEffect(() => {
    load(1, pageSize, emptyFilters);
    // 首屏与「综合/单节点」切换时重新拉取
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isAll]);

  const search = useCallback(() => {
    setPage(1);
    load(1, pageSize, filters);
  }, [load, pageSize, filters]);

  const reset = useCallback(() => {
    setFilters(emptyFilters);
    setPage(1);
    load(1, pageSize, emptyFilters);
  }, [load, pageSize]);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      // 综合视图已在本地持有全量合并结果，翻页只做切片，不再重新拉取所有节点
      if (!isAll) load(p, ps);
    },
    [load, isAll],
  );

  /** 拉取代理详情（查看抽屉） */
  const loadDetail = useCallback(
    async (record: ProxyItem): Promise<ProxyDetailResult | null> => {
      try {
        return await getProxyDetail(record.uuid);
      } catch (err) {
        message.error(reportError(err, "加载详情失败"));
        return null;
      }
    },
    [],
  );

  /** 新增 / 编辑：editUuid 为空表示新增（上游绑定即表单的 upstream_uuid 字段） */
  const submit = useCallback(
    async (editUuid: string | undefined, formData: ProxyFormData) => {
      if (editUuid) {
        await editProxy(editUuid, formData);
        message.success("编辑成功");
      } else {
        await addProxy(formData);
        message.success("新增成功");
      }
      load();
    },
    [load],
  );

  /** 启用 / 停用站点（配置改名下线 / 上线并重载，后端回写状态与文件路径） */
  const toggle = useCallback(
    async (record: ProxyItem, active: boolean) => {
      try {
        await toggleProxySite(record.uuid, active);
        message.success(active ? "站点已启用" : "站点已停用");
        load();
      } catch (err) {
        message.error(reportError(err, "切换站点状态失败"));
      }
    },
    [load],
  );

  const remove = useCallback(
    async (record: ProxyItem) => {
      try {
        await deleteProxy(record.uuid);
        message.success("删除成功");
        load();
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [load],
  );

  return {
    data,
    loading,
    page,
    pageSize,
    total,
    filters,
    setFilters,
    /** 是否综合视图（写操作需先切换到具体节点） */
    isAll,
    /** 综合视图的节点筛选值（空=全部节点） */
    nodeFilter,
    setNodeFilter,
    search,
    reset,
    changePage,
    loadDetail,
    submit,
    toggle,
    remove,
  };
}
