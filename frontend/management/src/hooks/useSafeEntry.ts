/** 安全入口数据逻辑：状态加载 / 启停 / 路径重置 / 登录地址复制 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  getSafeEntry,
  resetSafeEntry,
  toggleSafeEntry,
} from "@/api/safe_entry";
import { setSafeEntryEnabledFlag } from "@/api/client";
import { useAuth } from "@/context/AuthContext";
import type { SafeEntryInfo } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";
import { copyToClipboard } from "@/utils/clipboard";

export function useSafeEntry() {
  const { updateLoginPath } = useAuth();
  const [info, setInfo] = useState<SafeEntryInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [toggling, setToggling] = useState(false);
  const [resetting, setResetting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setInfo(await getSafeEntry());
    } catch (err) {
      message.error(reportError(err, "加载失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const toggle = useCallback(async (enabled: boolean) => {
    setToggling(true);
    try {
      const next = await toggleSafeEntry(enabled);
      setInfo(next);
      // 同步模块级启用标记：401 超时跳转（拦截页 / 常规登录页）据此判定
      setSafeEntryEnabledFlag(enabled);
      // 入口变更后同步登录页路径（缓存 + 上下文）：登出回跳走新入口，
      // 关闭时回常规 /login（缓存清除）
      updateLoginPath(next.loginUrl || "/login");
      message.success(enabled ? "安全入口已启用" : "安全入口已禁用");
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    } finally {
      setToggling(false);
    }
  }, []);

  /** 重置入口路径；不传 custom 表示随机生成 */
  const reset = useCallback(async (custom?: string) => {
    setResetting(true);
    try {
      const next = await resetSafeEntry(custom);
      setInfo(next);
      // 新入口写回缓存与上下文：登出回跳 / 会话超时跳转立即使用新地址
      if (next.loginUrl) updateLoginPath(next.loginUrl);
      message.success("安全入口路径已重置，请使用新地址访问登录页");
      return true;
    } catch (err) {
      message.error(reportError(err, "重置失败"));
      return false;
    } finally {
      setResetting(false);
    }
  }, []);

  return { info, loading, toggling, resetting, toggle, reset };
}

/** 复制完整登录地址；前端为 hash 路由，完整地址是 origin + #/<入口>/login */
export async function copyLoginUrl(loginUrl?: string) {
  if (!loginUrl) return;
  const ok = await copyToClipboard(`${window.location.origin}#${loginUrl}`);
  if (ok) {
    message.success("登录地址已复制");
  } else {
    message.error("复制失败，请手动选择地址栏文本复制");
  }
}
