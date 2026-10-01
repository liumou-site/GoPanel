/** 系统服务数据逻辑：状态快照加载 + 生命周期操作 + 多容器实例选择 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getServices, getService, serviceAction } from "@/api/services";
import type {
  ServiceAction,
  ServiceSnapshot,
  ServiceStatus,
} from "@/types/services/response";
import { reportError } from "@/utils/error";

export function useServices() {
  const [snapshot, setSnapshot] = useState<ServiceSnapshot | null>(null);
  const [loading, setLoading] = useState(false);
  const [busyName, setBusyName] = useState("");
  /** 单服务局部覆盖状态（切换目标容器后按选中实例刷新） */
  const [overrides, setOverrides] = useState<Record<string, ServiceStatus>>({});

  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      setSnapshot(await getServices());
      setOverrides({});
    } catch (e) {
      message.error(reportError(e, "获取服务状态"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  /** 切换服务的目标容器：仅请求该服务状态并局部覆盖（host 网络/挂载/站点数据随之变化） */
  const selectContainer = useCallback(
    async (name: string, containerID: string) => {
      try {
        const status = await getService(name, containerID);
        setOverrides((prev) => ({ ...prev, [name]: status }));
      } catch (e) {
        message.error(reportError(e, "切换目标容器"));
      }
    },
    [],
  );

  /** 执行生命周期操作，完成后刷新状态 */
  const run = useCallback(
    async (name: string, action: ServiceAction, label: string) => {
      setBusyName(name);
      try {
        await serviceAction(name, action);
        message.success(`${label}成功`);
        await refresh();
      } catch (e) {
        message.error(reportError(e, `${label}失败`));
      } finally {
        setBusyName("");
      }
    },
    [refresh],
  );

  return {
    snapshot,
    overrides,
    loading,
    busyName,
    refresh,
    run,
    selectContainer,
  };
}
