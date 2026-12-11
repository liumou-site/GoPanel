/** 病毒扫描数据逻辑：状态 / 设置 / 扫描动作 / 记录查询 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  deleteVirusQuarantine,
  getVirusFindings,
  getVirusQuarantine,
  getVirusScans,
  getVirusScanDetail,
  getVirusSettings,
  getVirusStatus,
  restoreVirusQuarantine,
  saveVirusSettings,
  startVirusScan,
  updateVirusDefs,
  uploadVirusDefs,
} from "@/api/virus";
import type { VirusSettings, VirusStatus } from "@/types/manager/virus";
import { reportError } from "@/utils/error";

export function useVirus() {
  const [status, setStatus] = useState<VirusStatus | null>(null);
  const [settings, setSettings] = useState<VirusSettings | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [st, se] = await Promise.all([
        getVirusStatus(),
        getVirusSettings(),
      ]);
      setStatus(st);
      setSettings(se);
    } catch (err) {
      message.error(reportError(err, "读取病毒扫描状态失败"));
      setStatus(null);
      setSettings(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const saveSettings = useCallback(async (patch: Partial<VirusSettings>) => {
    setActing(true);
    try {
      const next = await saveVirusSettings(patch);
      setSettings(next);
      setStatus((prev) => (prev ? { ...prev, settings: next } : prev));
      message.success("设置已保存");
      return true;
    } catch (err) {
      message.error(reportError(err, "保存设置失败"));
      return false;
    } finally {
      setActing(false);
    }
  }, []);

  const scan = useCallback(async (path: string, quarantine: string) => {
    setActing(true);
    try {
      const res = await startVirusScan({ path, quarantine });
      message.success("扫描任务已创建，可在任务中心查看进度");
      return res;
    } catch (err) {
      message.error(reportError(err, "发起扫描失败"));
      return null;
    } finally {
      setActing(false);
    }
  }, []);

  const updateDefs = useCallback(async () => {
    setActing(true);
    try {
      const res = await updateVirusDefs();
      message.success("病毒库更新任务已创建");
      return res.task_id;
    } catch (err) {
      message.error(reportError(err, "更新病毒库失败"));
      return null;
    } finally {
      setActing(false);
    }
  }, []);

  const uploadDefs = useCallback(
    async (file: File) => {
      setActing(true);
      try {
        await uploadVirusDefs(file);
        message.success("病毒库已导入并触发重载");
        await load();
        return true;
      } catch (err) {
        message.error(reportError(err, "导入病毒库失败"));
        return false;
      } finally {
        setActing(false);
      }
    },
    [load],
  );

  return {
    status,
    settings,
    loading,
    acting,
    load,
    saveSettings,
    scan,
    updateDefs,
    uploadDefs,
    listScans: getVirusScans,
    listFindings: getVirusFindings,
    listQuarantine: getVirusQuarantine,
    scanDetail: getVirusScanDetail,
    restore: restoreVirusQuarantine,
    remove: deleteVirusQuarantine,
  };
}
