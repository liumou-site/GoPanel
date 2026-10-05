/** 系统服务数据逻辑：状态快照加载 + 生命周期操作 + 在线安装任务 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getServices, installService, serviceAction } from "@/api/services";
import type { ServiceAction, ServiceSnapshot } from "@/types/services/response";
import { reportError } from "@/utils/error";

export function useServices() {
  const [snapshot, setSnapshot] = useState<ServiceSnapshot | null>(null);
  const [loading, setLoading] = useState(false);
  const [busyName, setBusyName] = useState("");
  const [installing, setInstalling] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      setSnapshot(await getServices());
    } catch (e) {
      message.error(reportError(e, "获取服务状态"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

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

  /** 在线安装：创建后台安装任务并返回任务 ID（弹窗轮询安装输出），失败返回空串 */
  const install = useCallback(async (name: string): Promise<string> => {
    setInstalling(name);
    try {
      const { task_id } = await installService(name);
      return task_id;
    } catch (e) {
      message.error(reportError(e, "创建安装任务失败"));
      return "";
    } finally {
      setInstalling("");
    }
  }, []);

  return {
    snapshot,
    loading,
    busyName,
    installing,
    refresh,
    run,
    install,
  };
}
