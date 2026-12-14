/** 上游资产数据逻辑：列表 / 分页 / 筛选 / 增删改 / 健康检测 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  addUpstream,
  deleteUpstream,
  editUpstream,
  getUpstreamList,
  checkUpstream,
  checkUpstreamAll,
} from "@/api/upstream";
import type {
  UpstreamFormData,
  UpstreamNodeBinding,
} from "@/types/manager/network/request";
import type { UpstreamItem } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";

export type UpstreamSubmitData = UpstreamFormData & {
  bindings: UpstreamNodeBinding[]; /** 绑定的后端节点（node_uuid + 权重 + 备用） */
};

/** 上游列表筛选条件（名称/后端节点模糊匹配，状态/在线/协议精确匹配） */
export interface UpstreamFilters {
  name: string; /** 上游名称模糊搜索关键字 */
  status?: string; /** 上游状态精确筛选（可选） */
  online?: string; /** 在线状态精确筛选（可选） */
  protocol?: string; /** 协议类型精确筛选（可选） */
  node: string; /** 后端节点地址模糊搜索关键字 */
}

export const emptyUpstreamFilters: UpstreamFilters = {
  name: "",
  status: undefined,
  online: undefined,
  protocol: undefined,
  node: "",
};

export function useUpstream() {
  const [data, setData] = useState<UpstreamItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [filters, setFilters] = useState<UpstreamFilters>(emptyUpstreamFilters);
  const [checking, setChecking] = useState(false);
  const [checkingUuid, setCheckingUuid] = useState<string | null>(null);

  const load = useCallback(
    async (p = page, ps = pageSize, f = filters) => {
      setLoading(true);
      try {
        const res = await getUpstreamList({
          page: p,
          size: ps,
          like_name: f.name || undefined,
          status: f.status,
          online: f.online,
          protocol: f.protocol,
          node: f.node || undefined,
        });
        setData(res.items || []);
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
    load(1, pageSize, emptyUpstreamFilters);
    // 仅首屏加载一次，后续分页/搜索由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const search = useCallback(() => {
    setPage(1);
    load(1, pageSize, filters);
  }, [load, pageSize, filters]);

  const reset = useCallback(() => {
    setFilters(emptyUpstreamFilters);
    setPage(1);
    load(1, pageSize, emptyUpstreamFilters);
  }, [load, pageSize]);

  /** 分页切换 */
  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      load(p, ps);
    },
    [load],
  );

  /** 新增 / 编辑：editUuid 为空表示新增 */
  const submit = useCallback(
    async (editUuid: string | undefined, formData: UpstreamSubmitData) => {
      if (editUuid) {
        await editUpstream(editUuid, formData);
        message.success("编辑成功");
      } else {
        await addUpstream(formData);
        message.success("新增成功");
      }
      load();
    },
    [load],
  );

  const remove = useCallback(
    async (record: UpstreamItem) => {
      try {
        const res = await deleteUpstream(record.uuid);
        if (res.unbound > 0) {
          message.success(`删除成功，已解除 ${res.unbound} 个绑定`);
        } else {
          message.success("删除成功");
        }
        load();
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [load],
  );

  const checkAll = useCallback(async () => {
    setChecking(true);
    try {
      const summary = await checkUpstreamAll();
      message.success(
        `检测完成：${summary.online} 组在线 / ${summary.offline} 组离线`,
      );
      load();
    } catch (err) {
      message.error(reportError(err, "全量检测失败"));
    } finally {
      setChecking(false);
    }
  }, [load]);

  const checkOne = useCallback(
    async (record: UpstreamItem) => {
      setCheckingUuid(record.uuid);
      try {
        const result = await checkUpstream(record.uuid);
        const nodes = result.nodes || [];
        const online = nodes.filter((n) => n.online === "on").length;
        const skipped = nodes.filter((n) => !n.online).length;
        const offline = nodes.length - online - skipped;
        const failed = nodes.find((n) => n.online === "off" && n.error);
        const detail = failed ? `，失败原因：${failed.error}` : "";
        message.success(
          `${record.name}：${online}/${nodes.length} 个节点在线` +
            (offline > 0 ? `（${offline} 离线）` : "") +
            (skipped > 0 ? `（${skipped} 跳过）` : "") +
            detail,
        );
        load();
      } catch (err) {
        message.error(reportError(err, "检测失败"));
      } finally {
        setCheckingUuid(null);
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
    checking,
    checkingUuid,
    setFilters,
    search,
    reset,
    changePage,
    submit,
    remove,
    checkAll,
    checkOne,
  };
}
