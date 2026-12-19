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
  const [checkingUuid, setCheckingUuid] = useState<string | null>(null);
  const [connectingUuid, setConnectingUuid] = useState<string | null>(null);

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
        const statusRes = await getBastionStatus();
        setStatus(statusRes);
        // 堡垒机功能由配置文件开关控制（默认关闭）：关闭时只展示宿主机终端
        // 开启指引，不再请求主机/分组接口（这些接口会统一返回 403）。
        if (statusRes.enabled === false) {
          setRows([]);
          setTotal(0);
          setGroups([]);
          return;
        }
        const [listRes, groupRes] = await Promise.all([
          getBastionList({
            page: p,
            size: ps,
            keyword: kw,
            group_uuid: g,
            status: st,
          }),
          getBastionGroups(),
        ]);
        setRows(listRes.items || []);
        setTotal(listRes.total || 0);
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

  /** 重命名分组；重命名不改变 uuid，筛选无需调整 */
  const renameGroup = useCallback(
    async (id: number, newName: string) => {
      await editBastionGroup(id, newName);
      message.success("分组重命名成功");
      await Promise.all([loadGroups(), load()]);
    },
    [load, loadGroups],
  );

  /** 删除分组；若当前正按该分组筛选则清除筛选 */
  const removeGroup = useCallback(
    async (id: number, uuid: string) => {
      await deleteBastionGroup(id);
      message.success("分组删除成功");
      if (groupFilter === uuid) setGroupFilter(undefined);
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

  /** 新增 / 编辑主机；editUuid 为空表示新增 */
  const submit = useCallback(
    async (editUuid: string | undefined, values: BastionHostFormData) => {
      if (editUuid) {
        await editBastion(editUuid, values);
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
        await deleteBastion(record.uuid);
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
      setCheckingUuid(record.uuid);
      try {
        const res = await checkBastionHost(record.uuid);
        if (res.status === "online") {
          message.success(`连接成功：${res.message}`);
        } else {
          message.warning(`连接失败：${res.message}`);
        }
        load();
      } catch (err) {
        message.error(reportError(err, "检测失败"));
      } finally {
        setCheckingUuid(null);
      }
    },
    [load],
  );

  /** 发起连接：取一次性票据后在新标签页打开 Web 终端 */
  const connect = useCallback(
    async (record: BastionHost, payload?: BastionConnectPayload) => {
      setConnectingUuid(record.uuid);
      try {
        const ticket = await connectBastionHost(record.uuid, payload);
        const base = import.meta.env.BASE_URL || "/";
        const url = `${location.origin}${base}#/bastion/terminal/${record.uuid}?ticket=${encodeURIComponent(ticket.ticket)}&name=${encodeURIComponent(ticket.name || record.name)}`;
        window.open(url, "_blank", "noopener");
      } catch (err) {
        message.error(reportError(err, "发起连接失败"));
      } finally {
        setConnectingUuid(null);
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
    checkingUuid,
    connectingUuid,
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
