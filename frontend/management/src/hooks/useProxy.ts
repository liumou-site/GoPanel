/** 反向代理数据逻辑：列表 / 分页 / 搜索筛选 / 增删改 / 编辑态上游绑定 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  addProxy,
  deleteProxy,
  editProxy,
  getProxyDetail,
  getProxyList,
  toggleProxySite,
} from "@/api/proxy";
import type {
  ProxyBindItem,
  ProxyFormData,
} from "@/types/manager/network/request";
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

export function useProxy() {
  const [data, setData] = useState<ProxyItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [filters, setFilters] = useState<ProxyFilters>(emptyFilters);

  const load = useCallback(
    async (p = page, ps = pageSize, f = filters) => {
      setLoading(true);
      try {
        const res = await getProxyList({
          page: p,
          size: ps,
          like_name: f.name || undefined,
          type: f.type,
          status: f.status,
          like_domain: f.domain || undefined,
          deploy_target: f.target,
        });
        setData(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, filters],
  );

  useEffect(() => {
    load(1, pageSize, emptyFilters);
    // 仅首屏加载一次，后续分页/搜索由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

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
      load(p, ps);
    },
    [load],
  );

  /** 拉取编辑态需要的上游绑定；失败时按无绑定处理，不阻断编辑 */
  const loadBinds = useCallback(
    async (record: ProxyItem): Promise<ProxyBindItem[]> => {
      try {
        const res = await getProxyDetail(record.uuid);
        return (res.upstreams || []).map((u) => ({
          upstream_uuid: u.uuid,
          weight: u.weight,
          backup: u.backup,
        }));
      } catch {
        return [];
      }
    },
    [],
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

  /** 新增 / 编辑：editUuid 为空表示新增 */
  const submit = useCallback(
    async (
      editUuid: string | undefined,
      formData: ProxyFormData,
      binds: ProxyBindItem[],
    ) => {
      const payload = { ...formData, upstreams: binds };
      if (editUuid) {
        await editProxy(editUuid, payload);
        message.success("编辑成功");
      } else {
        await addProxy(payload);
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
    search,
    reset,
    changePage,
    loadBinds,
    loadDetail,
    submit,
    toggle,
    remove,
  };
}
