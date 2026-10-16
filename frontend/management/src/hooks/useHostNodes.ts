/** 主机节点数据逻辑：列表 / 搜索 / 增删改 / 检测 / 令牌签发 / 配置推送 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  addHostNode,
  checkAllHostNodeUpgrade,
  checkHostNode,
  deleteHostNode,
  editHostNode,
  getHostNodeList,
  getHostNodeUpgrade,
  pushHostNodeConfig,
  resetHostNodeToken,
  upgradeHostNodes,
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
  const [checkingUpgrade, setCheckingUpgrade] = useState(false);
  const [upgrading, setUpgrading] = useState(false);

  /** 拉取列表；返回最新列表，便于调用方在同一次交互里直接统计 */
  const load = useCallback(
    async (
      p = page,
      ps = pageSize,
      name = searchName,
      status = statusFilter,
    ): Promise<HostNodeItem[]> => {
      setLoading(true);
      try {
        const res = await getHostNodeList({
          page: p,
          size: ps,
          name,
          status,
        });
        const list = res.list || [];
        setRows(list);
        setTotal(res.total || 0);
        return list;
      } catch (err) {
        message.error(reportError(err, "加载节点失败"));
        return [];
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

  /**
   * 新增 / 编辑：editUuid 为空表示新增。
   * 返回新节点 uuid 与一次性令牌明文（编辑时令牌为空串）——注册命令需要两者拼装。
   */
  const submit = useCallback(
    async (
      editUuid: string | undefined,
      values: HostNodeFormData,
    ): Promise<{ uuid: string; token: string }> => {
      if (editUuid) {
        await editHostNode(editUuid, values);
        message.success("编辑成功");
        load();
        return { uuid: editUuid, token: "" };
      }
      const res = await addHostNode(values);
      message.success("新增成功");
      load();
      return { uuid: res.uuid || "", token: res.token || "" };
    },
    [load],
  );

  /** 重新签发令牌：返回一次性明文令牌（旧令牌立即失效） */
  const resetToken = useCallback(
    async (record: HostNodeItem): Promise<string> => {
      const res = await resetHostNodeToken(record.uuid);
      message.success("令牌已重置");
      load();
      return res.token || "";
    },
    [load],
  );

  const remove = useCallback(
    async (record: HostNodeItem) => {
      try {
        await deleteHostNode(record.uuid);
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
   * 后端仅支持按节点 UUID 检测，因此逐台串行调用。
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
          await checkHostNode(item.uuid);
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
      await pushHostNodeConfig(record.uuid, {
        type: "caddyfile",
        name: "nodes-sync.caddyfile",
        content: `# ${record.name} 配置推送测试\n`,
      });
      message.success("推送成功");
    } catch (err) {
      message.error(reportError(err, "推送失败"));
    }
  }, []);

  /** 检查单个节点的升级状态（会去节点查一次发布源，比探测慢） */
  const checkUpgrade = useCallback(
    async (record: HostNodeItem) => {
      setCheckingUpgrade(true);
      try {
        const view = await getHostNodeUpgrade(record.uuid);
        message.success(
          view.upgradable
            ? `${record.name} 可升级到 ${view.latest_version}`
            : `${record.name} ${view.message || "已是最新版本"}`,
        );
        await load();
      } catch (err) {
        message.error(reportError(err, "检查节点升级失败"));
      } finally {
        setCheckingUpgrade(false);
      }
    },
    [load],
  );

  /** 批量检查全部在线节点的升级状态 */
  const checkUpgradeAll = useCallback(async () => {
    setCheckingUpgrade(true);
    try {
      const result = await checkAllHostNodeUpgrade();
      const list = await load();
      const upgradable = list.filter((item) => item.upgradable).length;
      if (result.failed > 0) {
        message.warning(
          `已检查 ${result.succeeded} 台，${result.failed} 台不可达；其中 ${upgradable} 台可升级`,
        );
      } else {
        message.success(
          `已检查 ${result.succeeded} 台，其中 ${upgradable} 台可升级`,
        );
      }
      return result;
    } catch (err) {
      message.error(reportError(err, "批量检查升级失败"));
      return null;
    } finally {
      setCheckingUpgrade(false);
    }
  }, [load]);

  /**
   * 下发升级指令（uuids 为空表示由服务端自动挑选「在线且可升级」的节点）。
   *
   * restart 固定为 true：用户点「更新 Agent」的意图就是升上去，
   * 只下载不重启反而会留下一个「升级包就绪但版本没变」的迷惑状态。
   */
  const upgrade = useCallback(
    async (uuids: string[]) => {
      setUpgrading(true);
      try {
        const result = await upgradeHostNodes(uuids, true);
        await load();
        if (result.failed === 0) {
          message.success(
            `已向 ${result.succeeded} 台节点下发升级指令，后台下载完成后自动重启生效`,
          );
          return result;
        }
        // 失败明细直接摆出来：批量场景下「有几台失败」比「全都成功」更需要立即看到
        const detail = result.items
          .filter((item) => !item.success)
          .slice(0, 5)
          .map((item) => `${item.name}：${item.message}`)
          .join("；");
        message.warning(
          `已下发 ${result.succeeded} 台，${result.failed} 台失败 —— ${detail}${
            result.failed > 5 ? " …" : ""
          }`,
        );
        return result;
      } catch (err) {
        message.error(reportError(err, "下发升级指令失败"));
        return null;
      } finally {
        setUpgrading(false);
      }
    },
    [load],
  );

  return {
    rows,
    loading,
    page,
    pageSize,
    total,
    searchName,
    statusFilter,
    checking,
    checkingUpgrade,
    upgrading,
    setSearchName,
    setStatusFilter,
    search,
    changePage,
    load,
    submit,
    resetToken,
    remove,
    check,
    push,
    checkUpgrade,
    checkUpgradeAll,
    upgrade,
  };
}
