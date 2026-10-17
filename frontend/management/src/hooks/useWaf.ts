/** WAF 数据逻辑：状态 / 设置 / 规则 / 站点 / 日志 / 安装动作 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  applyWaf,
  getWafLogs,
  getWafRules,
  getWafSettings,
  getWafSites,
  getWafStatus,
  installWafCrs,
  installWafEngine,
  saveWafSettings,
} from "@/api/waf";
import type { WafSettings, WafStatus } from "@/types/manager/waf";
import { reportError } from "@/utils/error";

export function useWaf() {
  const [status, setStatus] = useState<WafStatus | null>(null);
  const [settings, setSettings] = useState<WafSettings | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [st, se] = await Promise.all([getWafStatus(), getWafSettings()]);
      setStatus(st);
      setSettings(se);
    } catch (err) {
      message.error(reportError(err, "读取 WAF 状态失败"));
      setStatus(null);
      setSettings(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const saveSettings = useCallback(
    async (patch: Partial<WafSettings>) => {
      setActing(true);
      try {
        const next = await saveWafSettings(patch);
        setSettings(next);
        message.success("设置已保存（应用后生效）");
        return true;
      } catch (err) {
        message.error(reportError(err, "保存设置失败"));
        return false;
      } finally {
        setActing(false);
      }
    },
    [],
  );

  const apply = useCallback(async () => {
    setActing(true);
    try {
      const res = await applyWaf();
      message.success(res.message || "已应用");
      load();
      return true;
    } catch (err) {
      message.error(reportError(err, "应用失败"));
      return false;
    } finally {
      setActing(false);
    }
  }, [load]);

  const installEngine = useCallback(async () => {
    setActing(true);
    try {
      const res = await installWafEngine();
      message.success(res.output || "引擎安装完成");
      load();
      return true;
    } catch (err) {
      message.error(reportError(err, "引擎安装失败"));
      return false;
    } finally {
      setActing(false);
    }
  }, [load]);

  const installCrs = useCallback(async () => {
    setActing(true);
    try {
      const res = await installWafCrs();
      message.success(res.message || "CRS 安装完成");
      load();
      return true;
    } catch (err) {
      message.error(reportError(err, "CRS 安装失败"));
      return false;
    } finally {
      setActing(false);
    }
  }, [load]);

  const listRules = useCallback(async (params: { page?: number; size?: number; enabled?: string }) => {
    return getWafRules(params);
  }, []);

  const listLogs = useCallback(async (params: { page?: number; size?: number }) => {
    return getWafLogs(params);
  }, []);

  const listSites = useCallback(async () => {
    return getWafSites();
  }, []);

  return {
    status,
    settings,
    loading,
    acting,
    load,
    saveSettings,
    apply,
    installEngine,
    installCrs,
    listRules,
    listLogs,
    listSites,
  };
}
