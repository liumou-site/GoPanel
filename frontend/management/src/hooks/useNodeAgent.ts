/** 本机接入（子节点侧）数据逻辑：状态查询 / 提交申请 / 轮询审批 / 解除接入 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  getNodeAgentSelf,
  joinNodeAgent,
  leaveNodeAgent,
  refreshNodeAgent,
} from "@/api/hostnode";
import type { NodeAgentSelf } from "@/types/host/response";
import { reportError } from "@/utils/error";

/**
 * 规范化用户手填的主节点地址：缺协议时补 http://，去掉尾斜杠与空白。
 * 后端会做严格校验（必须 http/https 且带主机），这里只做「少打几个字」的友好处理。
 */
export function normalizeMasterURL(master: string): string {
  const value = master.trim().replace(/\/+$/, "");
  if (!value) return "";
  return /^https?:\/\//i.test(value) ? value : `http://${value}`;
}

export function useNodeAgent() {
  const [self, setSelf] = useState<NodeAgentSelf | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setSelf(await getNodeAgentSelf());
    } catch (err) {
      message.error(reportError(err, "加载本机接入状态失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  /** 提交接入申请：只填主节点地址，等主节点管理员同意后下发专属 API Key */
  const save = useCallback(
    async (master: string) => {
      const normalized = normalizeMasterURL(master);
      if (!normalized) {
        message.error("主节点地址不能为空");
        return false;
      }
      setSaving(true);
      try {
        const result = await joinNodeAgent({ master: normalized });
        if (result.applied) {
          message.success("接入申请已提交，等待主节点管理员同意");
        } else {
          // 地址已落库，只是主节点暂不可达：提示可重试，不报失败
          message.warning(
            `主节点地址已保存，但提交申请失败：${result.warning || "未知原因"}。网络恢复后重新提交一次即可`,
          );
        }
        await load();
        return true;
      } catch (err) {
        message.error(reportError(err, "提交接入申请失败"));
        return false;
      } finally {
        setSaving(false);
      }
    },
    [load],
  );

  /** 轮询审批结果：同意后本机自动领取专属 API Key */
  const refresh = useCallback(async () => {
    setSaving(true);
    try {
      const state = await refreshNodeAgent();
      if (state.status === "approved") {
        message.success("接入申请已通过，已领取专属 API Key");
      } else if (state.status === "rejected") {
        message.warning(
          `接入申请被拒绝：${state.remark || "主节点未说明原因"}`,
        );
      } else {
        message.info("申请仍在审批中，请稍后再试");
      }
      await load();
      return true;
    } catch (err) {
      message.error(reportError(err, "刷新审批结果失败"));
      return false;
    } finally {
      setSaving(false);
    }
  }, [load]);

  /** 解除接入：本机立即停止响应任何主节点的请求 */
  const clear = useCallback(async () => {
    setSaving(true);
    try {
      await leaveNodeAgent();
      message.success("已解除接入");
      await load();
      return true;
    } catch (err) {
      message.error(reportError(err, "解除接入失败"));
      return false;
    } finally {
      setSaving(false);
    }
  }, [load]);

  return { self, loading, saving, load, save, refresh, clear };
}
