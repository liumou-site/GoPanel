/** 本机接入（子节点侧）数据逻辑：状态查询 / 保存接入 / 解除接入 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  getNodeAgentSelf,
  joinNodeAgent,
  leaveNodeAgent,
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

  /** 保存接入信息（主节点地址 + 令牌）；保存成功即尝试向主节点完成注册 */
  const save = useCallback(
    async (master: string, token: string) => {
      const normalized = normalizeMasterURL(master);
      if (!normalized || !token.trim()) {
        message.error("主节点地址与接入令牌都不能为空");
        return false;
      }
      setSaving(true);
      try {
        const result = await joinNodeAgent({
          master: normalized,
          token: token.trim(),
        });
        if (result.registered) {
          message.success("接入信息已保存，并已在主节点完成节点注册");
        } else {
          // 接入信息已落库，只是主节点暂不可达：提示可重试，不报失败
          message.warning(
            `接入信息已保存，但向主节点注册失败：${result.warning || "未知原因"}。网络恢复后重新保存一次即可`,
          );
        }
        await load();
        return true;
      } catch (err) {
        message.error(reportError(err, "保存接入信息失败"));
        return false;
      } finally {
        setSaving(false);
      }
    },
    [load],
  );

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

  return { self, loading, saving, load, save, clear };
}
