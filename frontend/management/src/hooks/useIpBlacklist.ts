/** IP 黑名单数据逻辑：30 秒轮询列表 / 单条与全部解锁 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getIpBlacklist, unlockIpBlacklist } from "@/api/ip_blacklist";
import type {
  IpBlacklistItem,
  IpBlacklistResult,
} from "@/types/manager/network/response";
import { reportError } from "@/utils/error";

/** 黑名单轮询间隔（毫秒） */
const POLL_INTERVAL = 30000;

export function useIpBlacklist() {
  const [data, setData] = useState<IpBlacklistItem[]>([]);
  const [policy, setPolicy] = useState<IpBlacklistResult | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getIpBlacklist();
      setData(res.list || []);
      setPolicy(res);
    } catch (err) {
      message.error(reportError(err, "加载失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
    const timer = window.setInterval(load, POLL_INTERVAL);
    return () => window.clearInterval(timer);
  }, [load]);

  /** 解锁单条 IP；不传 IP 表示全部解锁 */
  const unlock = useCallback(
    async (ip?: string) => {
      try {
        const res = await unlockIpBlacklist(ip);
        message.success(`已解锁 ${res.unlocked?.length || 0} 个 IP`);
        load();
      } catch (err) {
        message.error(reportError(err, "解锁失败"));
      }
    },
    [load],
  );

  return { data, policy, loading, load, unlock };
}

/** 剩余锁定时间文案 */
export function remainingText(seconds: number): string {
  if (seconds <= 0) {
    return "即将解除";
  }
  if (seconds < 60) {
    return `${seconds} 秒`;
  }
  return `${Math.ceil(seconds / 60)} 分钟`;
}

/** 锁定策略文案 */
export function policyText(policy: IpBlacklistResult | null): string {
  if (!policy?.enabled) {
    return "未启用（可通过 -login-lock-max 0 或配置 server.login-lock-max 关闭）";
  }
  return `已启用：连续失败 ${policy.config.maxFailures} 次锁定 ${Math.round(
    policy.config.lockSeconds / 60,
  )} 分钟`;
}
