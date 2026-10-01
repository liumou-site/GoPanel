/** 主机节点数据逻辑：列表 / 搜索 / 增删改 / 检测 / 配置推送 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  addHostNode,
  checkHostNode,
  deleteHostNode,
  editHostNode,
  getHostNodeList,
  pushHostNodeConfig,
} from "@/api/hostnode";
import type { HostNodeFormData } from "@/types/host/request";
import type { HostNodeItem } from "@/types/host/response";
import { reportError } from "@/utils/error";

export function useHostNodes() {
  const [rows, setRows] = useState<HostNodeItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [searchName, setSearchName] = useState("");
  const [statusFilter, setStatusFilter] = useState<string | undefined>();
  const [checking, setChecking] = useState(false);

  const load = useCallback(
    async (
      p = page,
      ps = pageSize,
      name = searchName,
      status = statusFilter,
    ) => {
      setLoading(true);
      try {
        const res = await getHostNodeList({
          page: p,
          size: ps,
          name,
          status,
        });
        setRows(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载节点失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, searchName, statusFilter],
  );

  useEffect(() => {
    load(1, 20, "", undefined);
    // 仅首屏加载一次，后续分页/搜索由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const search = useCallback(() => {
    setPage(1);
    load(1, pageSize, searchName, statusFilter);
  }, [load, pageSize, searchName, statusFilter]);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      load(p, ps, searchName, statusFilter);
    },
    [load, searchName, statusFilter],
  );

  /** 新增 / 编辑：editId 为空表示新增 */
  const submit = useCallback(
    async (editId: number | undefined, values: HostNodeFormData) => {
      if (editId) {
        await editHostNode(editId, values);
        message.success("编辑成功");
      } else {
        await addHostNode(values);
        message.success("新增成功");
      }
      load();
    },
    [load],
  );

  const remove = useCallback(
    async (record: HostNodeItem) => {
      try {
        await deleteHostNode(record.id);
        message.success("删除成功");
        load();
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [load],
  );

  /**
   * 连通性检测：单行点检传 record，工具栏按钮遍历当前列表。
   * 后端仅支持按节点 ID 检测，因此逐台串行调用。
   */
  const check = useCallback(
    async (record?: HostNodeItem) => {
      setChecking(true);
      try {
        const targets = record ? [record] : rows;
        if (targets.length === 0) {
          message.info("暂无节点可检测");
          return;
        }
        for (const item of targets) {
          await checkHostNode(item.id);
        }
        message.success("检查完成");
        load();
      } catch (err) {
        message.error(reportError(err, "检查失败"));
      } finally {
        setChecking(false);
      }
    },
    [load, rows],
  );

  const push = useCallback(async (record: HostNodeItem) => {
    try {
      await pushHostNodeConfig(record.id, {
        type: "caddyfile",
        name: "nodes-sync.caddyfile",
        content: `# ${record.name} 配置推送测试\n`,
      });
      message.success("推送成功");
    } catch (err) {
      message.error(reportError(err, "推送失败"));
    }
  }, []);

  return {
    rows,
    loading,
    page,
    pageSize,
    total,
    searchName,
    statusFilter,
    checking,
    setSearchName,
    setStatusFilter,
    search,
    changePage,
    load,
    submit,
    remove,
    check,
    push,
  };
}
