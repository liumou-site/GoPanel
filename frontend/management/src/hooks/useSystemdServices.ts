/** systemd 原生服务数据逻辑：列表、详情抽屉与生命周期操作 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  getSystemdDetail,
  getSystemdUnits,
  systemdAction,
} from "@/api/systemd";
import type {
  SystemdAction,
  SystemdDetail,
  SystemdInventory,
} from "@/types/systemd/response";
import { reportError } from "@/utils/error";

export function useSystemdServices() {
  const [inventory, setInventory] = useState<SystemdInventory | null>(null);
  const [loading, setLoading] = useState(false);
  const [busyUnit, setBusyUnit] = useState("");
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<SystemdDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailUnit, setDetailUnit] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      setInventory(await getSystemdUnits());
    } catch (e) {
      message.error(reportError(e, "读取 systemd 服务列表"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  const loadDetail = useCallback(async (name: string) => {
    setDetailUnit(name);
    setDetailLoading(true);
    try {
      setDetail(await getSystemdDetail(name));
    } catch (e) {
      message.error(reportError(e, "读取服务详情"));
      setDetail(null);
    } finally {
      setDetailLoading(false);
    }
  }, []);

  const openDetail = useCallback(
    (name: string) => {
      setDetailOpen(true);
      void loadDetail(name);
    },
    [loadDetail],
  );

  const closeDetail = useCallback(() => {
    setDetailOpen(false);
    setDetail(null);
    setDetailUnit("");
  }, []);

  /** 执行启动 / 停止 / 重启 / 自启操作，完成后刷新列表；详情抽屉打开时同步刷新 */
  const run = useCallback(
    async (name: string, action: SystemdAction, label: string) => {
      setBusyUnit(name);
      try {
        await systemdAction(name, action);
        message.success(`${label}成功`);
        await refresh();
        if (detailOpen && detailUnit === name) {
          await loadDetail(name);
        }
        return true;
      } catch (e) {
        message.error(reportError(e, `${label}失败`));
        return false;
      } finally {
        setBusyUnit("");
      }
    },
    [detailOpen, detailUnit, loadDetail, refresh],
  );

  return {
    inventory,
    loading,
    busyUnit,
    detailOpen,
    detail,
    detailLoading,
    refresh,
    openDetail,
    closeDetail,
    run,
  };
}
