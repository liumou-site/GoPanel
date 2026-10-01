/** 堡垒机主机数据逻辑：列表/分页/筛选/连通性检测/连接票据/安全码门禁。 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  addBastion,
  checkBastionHost,
  connectBastionHost,
  addBastionGroup,
  deleteBastionGroup,
  deleteBastion,
  editBastion,
  getBastionGroups,
  getBastionList,
  getBastionSecurity,
  getBastionStatus,
  editBastionGroup,
} from "@/api/bastion";
import type { BastionHost, BastionStatus } from "@/types/bastion/response";
import type { BastionHostFormData } from "@/types/bastion/request";
import type { BastionConnectPayload } from "@/types/bastion/request";
import type { BastionGroup } from "@/types/bastion/response";
import { reportError } from "@/utils/error";

export function useBastion() {
  const [rows, setRows] = useState<BastionHost[]>([]);
  const [status, setStatus] = useState<BastionStatus | null>(null);
  const [groups, setGroups] = useState<BastionGroup[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [keyword, setKeyword] = useState("");
  const [groupFilter, setGroupFilter] = useState<string | undefined>();
  const [statusFilter, setStatusFilter] = useState<string | undefined>();
  const [checkingId, setCheckingId] = useState<number | null>(null);
  const [connectingId, setConnectingId] = useState<number | null>(null);

  const load = useCallback(
    async (
      p = page,
      ps = pageSize,
      kw = keyword,
      g = groupFilter,
      st = statusFilter,
    ) => {
      setLoading(true);
      try {
        const [listRes, statusRes, groupRes] = await Promise.all([
          getBastionList({
            page: p,
            size: ps,
            keyword: kw,
            group: g,
            status: st,
          }),
          getBastionStatus(),
          getBastionGroups(),
        ]);
        setRows(listRes.list || []);
        setTotal(listRes.total || 0);
        setStatus(statusRes);
        setGroups(groupRes.list || []);
      } catch (err) {
        message.error(reportError(err, "加载主机列表失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, keyword, groupFilter, statusFilter],
  );

  /** 刷新分组列表（分组管理界面变更后调用） */
  const loadGroups = useCallback(async () => {
    try {
      const res = await getBastionGroups();
      setGroups(res.list || []);
    } catch (err) {
      message.error(reportError(err, "加载分组失败"));
    }
  }, []);

  /** 创建分组；成功后刷新分组与当前筛选 */
  const createGroup = useCallback(
    async (name: string) => {
      await addBastionGroup(name);
      message.success("分组创建成功");
      await Promise.all([loadGroups(), load()]);
    },
    [load, loadGroups],
  );

  /** 重命名分组；若当前正按该分组筛选则同步更新筛选值 */
  const renameGroup = useCallback(
    async (id: number, oldName: string, newName: string) => {
      await editBastionGroup(id, newName);
      message.success("分组重命名成功");
      if (groupFilter === oldName) setGroupFilter(newName);
      await Promise.all([loadGroups(), load()]);
    },
    [load, loadGroups, groupFilter],
  );

  /** 删除分组；若当前正按该分组筛选则清除筛选 */
  const removeGroup = useCallback(
    async (id: number, name: string) => {
      await deleteBastionGroup(id);
      message.success("分组删除成功");
      if (groupFilter === name) setGroupFilter(undefined);
      await Promise.all([loadGroups(), load()]);
    },
    [load, loadGroups, groupFilter],
  );

  useEffect(() => {
    load(1, 20, "", undefined, undefined);
    // 仅首屏加载一次，后续分页/筛选由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const search = useCallback(() => {
    setPage(1);
    load(1, pageSize, keyword, groupFilter, statusFilter);
  }, [load, pageSize, keyword, groupFilter, statusFilter]);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      load(p, ps, keyword, groupFilter, statusFilter);
    },
    [load, keyword, groupFilter, statusFilter],
  );

  /** 新增 / 编辑主机；editId 为空表示新增 */
  const submit = useCallback(
    async (editId: number | undefined, values: BastionHostFormData) => {
      if (editId) {
        await editBastion(editId, values);
        message.success("编辑成功");
      } else {
        await addBastion(values);
        message.success("新增成功");
      }
      load();
    },
    [load],
  );

  const remove = useCallback(
    async (record: BastionHost) => {
      try {
        await deleteBastion(record.id);
        message.success("删除成功");
        load();
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [load],
  );

  /** 连通性检测：使用托管凭据实际拨号，回写在线状态 */
  const check = useCallback(
    async (record: BastionHost) => {
      setCheckingId(record.id);
      try {
        const res = await checkBastionHost(record.id);
        if (res.status === "online") {
          message.success(`连接成功：${res.message}`);
        } else {
          message.warning(`连接失败：${res.message}`);
        }
        load();
      } catch (err) {
        message.error(reportError(err, "检测失败"));
      } finally {
        setCheckingId(null);
      }
    },
    [load],
  );

  /** 发起连接：取一次性票据后在新标签页打开 Web 终端 */
  const connect = useCallback(
    async (record: BastionHost, payload?: BastionConnectPayload) => {
      setConnectingId(record.id);
      try {
        const ticket = await connectBastionHost(record.id, payload);
        const base = import.meta.env.BASE_URL || "/";
        const url = `${location.origin}${base}#/bastion/terminal/${record.id}?ticket=${encodeURIComponent(ticket.ticket)}&name=${encodeURIComponent(ticket.name || record.name)}`;
        window.open(url, "_blank", "noopener");
      } catch (err) {
        message.error(reportError(err, "发起连接失败"));
      } finally {
        setConnectingId(null);
      }
    },
    [],
  );

  /**
   * 安全码门禁：安全码开启且本次会话未通过校验时返回 false，
   * 由页面先弹出安全码校验框，通过后再继续动作。
   * 状态查询失败时按「需校验」处理，避免绕过门禁。
   */
  const ensureSecurityPassed = useCallback(async () => {
    if (!status?.security?.enabled) return true;
    try {
      const sec = await getBastionSecurity();
      return !sec.required;
    } catch {
      return false;
    }
  }, [status?.security?.enabled]);

  return {
    rows,
    status,
    groups,
    loading,
    page,
    pageSize,
    total,
    keyword,
    groupFilter,
    statusFilter,
    checkingId,
    connectingId,
    setKeyword,
    setGroupFilter,
    setStatusFilter,
    search,
    changePage,
    load,
    loadGroups,
    submit,
    remove,
    check,
    connect,
    ensureSecurityPassed,
    createGroup,
    renameGroup,
    removeGroup,
  };
}
