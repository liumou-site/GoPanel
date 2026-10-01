/** 防火墙数据逻辑：状态/环境探测 + 启停重启 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getFirewallStatus, toggleFirewall } from "@/api/firewall";
import type {
  FirewallEnvironment,
  FirewallPermission,
  FirewallStatus,
} from "@/types/firewall/response";
import { reportError } from "@/utils/error";

export function useFirewall() {
  const [status, setStatus] = useState<FirewallStatus | null>(null);
  const [env, setEnv] = useState<FirewallEnvironment | null>(null);
  const [permission, setPermission] = useState<FirewallPermission | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getFirewallStatus();
      setStatus(res.status);
      setEnv(res.environment);
      setPermission(res.permission);
    } catch (err) {
      message.error(reportError(err, "读取防火墙状态失败"));
      setStatus(null);
      setEnv(null);
      setPermission(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const act = useCallback(
    async (action: "enable" | "disable" | "restart") => {
      setActing(true);
      try {
        await toggleFirewall(action, status?.backend);
        message.success("操作成功");
        load();
      } catch (err) {
        message.error(reportError(err, "操作失败"));
      } finally {
        setActing(false);
      }
    },
    [load, status?.backend],
  );

  return {
    status,
    env,
    permission,
    loading,
    acting,
    backend: status?.backend || "",
    // 「能管理」= 有可用且受支持的实现，并且当前权限确实能改规则
    manageable: Boolean(
      status?.available && status?.supported && permission?.can_write,
    ),
    load,
    act,
  };
}
