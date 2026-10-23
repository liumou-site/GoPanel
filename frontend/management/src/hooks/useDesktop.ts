/**
 * 远程桌面数据逻辑：环境自检 + 准入信息
 *
 * 与 /desktop/status、/desktop/access 一一对应：
 * - status 用于状态卡片与「能否打开桌面」判定；
 * - access 复用 [terminal] allow_ips（桌面等价于坐在物理机前），
 *   与宿主机终端共用同一份白名单，因此直接复用 SSHTerminalAccess 结构。
 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { fetchDesktopAccess, getDesktopStatus } from "@/api/desktop";
import type { DesktopStatus } from "@/types/desktop/response";
import type { SSHTerminalAccess } from "@/types/ssh/terminal";
import { reportError } from "@/utils/error";

export function useDesktop() {
  const [status, setStatus] = useState<DesktopStatus | null>(null);
  const [access, setAccess] = useState<SSHTerminalAccess | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [statusRes, accessRes] = await Promise.all([
        getDesktopStatus(),
        fetchDesktopAccess(),
      ]);
      setStatus(statusRes);
      setAccess(accessRes);
    } catch (err) {
      message.error(reportError(err, "读取远程桌面环境失败"));
      setStatus(null);
      setAccess(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  return { status, access, loading, load };
}
