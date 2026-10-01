/** SSH 数据逻辑：服务状态/环境探测 + 重载重启 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getSSHStatus, restartSSH } from "@/api/ssh";
import type { SSHEnvironment, SSHStatus } from "@/types/ssh/response";
import { reportError } from "@/utils/error";

export function useSSH() {
  const [status, setStatus] = useState<SSHStatus | null>(null);
  const [env, setEnv] = useState<SSHEnvironment | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getSSHStatus();
      setStatus(res.status);
      setEnv(res.environment);
    } catch (err) {
      message.error(reportError(err, "读取 SSH 状态失败"));
      setStatus(null);
      setEnv(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  /** 重载/重启 SSH 服务（配置变更后使新配置生效） */
  const restart = useCallback(
    async (action: "reload" | "restart") => {
      setActing(true);
      try {
        await restartSSH(action);
        message.success(
          action === "reload" ? "SSH 服务已重载" : "SSH 服务已重启",
        );
        load();
      } catch (err) {
        message.error(reportError(err, "SSH 服务操作失败"));
      } finally {
        setActing(false);
      }
    },
    [load],
  );

  return { status, env, loading, acting, load, restart };
}
