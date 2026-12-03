/** 入口状态 hook：查询安全入口 / 安装向导 / 数据库连接状态 */

import { useCallback, useEffect, useRef, useState } from "react";
import { message } from "antd";
import { fetchEntryState, type EntryState } from "./entry";

export function useEntryState(): EntryState & {
  entryReady: boolean; /** 入口状态是否已查询完成 */
  backendHint: string; /** 后端不可达时的排查指引 */
  refreshEntry: () => void; /** 重新查询入口状态（安装完成后刷新 installed 等） */
} {
  const [state, setState] = useState<EntryState>(() => ({
    safeEntryEnabled: false,
    loginPath: "/login",
    installed: true,
    setupPath: "/setup",
    dbType: "",
    dbDatabase: "",
  }));
  const [entryReady, setEntryReady] = useState(false);
  const [backendHint, setBackendHint] = useState("");
  // 卸载后不再 setState，避免「已卸载组件更新」告警
  const mountedRef = useRef(true);
  useEffect(() => {
    // StrictMode 开发模式会先执行一次 cleanup 再重新挂载；只写 cleanup 会让
    // mountedRef 永久为 false，入口状态永远停在加载态。挂载时重置为 true。
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const refreshEntry = useCallback(() => {
    fetchEntryState()
      .then(({ state: next, backendHint: hint }) => {
        if (!mountedRef.current) return;
        setState(next);
        setBackendHint(hint);
        if (hint) message.error("后端服务不可用，请检查容器日志");
      })
      .finally(() => {
        if (mountedRef.current) setEntryReady(true);
      });
  }, []);

  // 挂载时首次查询；安装完成后可调用 refreshEntry 重查
  useEffect(() => {
    refreshEntry();
  }, [refreshEntry]);

  return { ...state, entryReady, backendHint, refreshEntry };
}
