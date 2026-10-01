/** 安装向导数据逻辑：提交管理员配置 + 安装进度轮询 */

import { useCallback, useEffect, useRef, useState } from "react";
import { fetchSetupProgress, submitSetupAdmin } from "@/api/setup";
import { setLoginPath as persistLoginPath } from "@/api/client/token";
import { useAuth } from "@/context/AuthContext";
import { reportError } from "@/utils/error";

const POLL_INTERVAL = 1000;
const POLL_TIMEOUT = 300000; // 5 分钟超时

export function useSetupInstall() {
  const { refreshEntry } = useAuth();
  const [loading, setLoading] = useState(false);
  const [installing, setInstalling] = useState(false);
  const [progress, setProgress] = useState(0);
  const [progressInfo, setProgressInfo] = useState("安装中，请稍候...");
  const [installError, setInstallError] = useState("");
  const [finished, setFinished] = useState(false);
  // 安装成功后后端下发的安全入口登录页路径（未启用安全入口时为空串）
  const [loginPath, setLoginPath] = useState("");
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const startTimeRef = useRef<number>(0);

  const clearPoll = useCallback(() => {
    if (pollRef.current) {
      clearInterval(pollRef.current);
      pollRef.current = null;
    }
  }, []);

  useEffect(() => clearPoll, [clearPoll]);

  const fetchProgress = async (): Promise<boolean> => {
    try {
      const res = await fetchSetupProgress();
      if (res && res.TotalSize > 0) {
        const pct = Math.min(
          100,
          Math.round((res.Finished / res.TotalSize) * 100),
        );
        setProgress(pct);
        if (res.Summary) setProgressInfo(res.Summary);
      }
      if (res && res.Finished >= res.TotalSize && res.TotalSize > 0) {
        console.log("[GoPanel] 安装进度轮询完成", {
          TotalSize: res.TotalSize,
          Finished: res.Finished,
          Summary: res.Summary,
        });
        return true;
      }
      console.log("[GoPanel] 安装进度尚未完成", res);
      return false;
    } catch (err) {
      // 轮询出错不中断，继续尝试；打印完整错误便于控制台定位
      // （历史问题：安装完成入口生效后 /api/progress 未携带 EntranceCode 头被 401）
      console.error("[GoPanel] 安装进度轮询失败", err);
      return false;
    }
  };

  const startPolling = useCallback(() => {
    startTimeRef.current = Date.now();
    setProgress(0);
    setProgressInfo("安装中，请稍候...");
    console.log("[GoPanel] 开始轮询安装进度 GET /api/progress");
    pollRef.current = setInterval(async () => {
      // 超时处理
      if (Date.now() - startTimeRef.current > POLL_TIMEOUT) {
        clearPoll();
        console.error("[GoPanel] 安装进度轮询超时（5 分钟），终止轮询");
        setInstallError("安装超时，请检查日志后重试");
        return;
      }
      const done = await fetchProgress();
      if (done) {
        clearPoll();
        setProgress(100);
        setProgressInfo("安装成功！");
        console.log("[GoPanel] 安装成功，1.5s 后跳转登录入口");
        setTimeout(() => setFinished(true), 1500);
      }
    }, POLL_INTERVAL);
  }, [clearPoll]);

  /** 提交管理员配置并开始安装：成功返回 true */
  const submitAdmin = useCallback(
    async (values: Record<string, unknown>) => {
      setLoading(true);
      setInstallError("");
      try {
        const res = await submitSetupAdmin(values as never);
        console.log("[GoPanel] 安装提交成功", {
          loginPath: res?.loginPath,
          entranceToken: res?.entranceToken,
        });
        // 安全入口 token（随机路径段）：立即写入本地记忆，使安装完成后的请求
        // （如 /api/progress 轮询）自动携带 EntranceCode 头通过安全入口校验，
        // 避免「安装完成 → 入口立即生效 → 请求无入口 → 401 安全入口路径无效」
        if (res && typeof res.entranceToken === "string" && res.entranceToken) {
          persistLoginPath(`/${res.entranceToken}/login`);
          console.log(
            "[GoPanel] 已记忆安全入口登录路径",
            `/${res.entranceToken}/login`,
          );
        }
        // 记录后端下发的安全入口登录页路径，安装完成后用于自动跳转
        if (res && typeof res.loginPath === "string" && res.loginPath) {
          setLoginPath(res.loginPath);
        }
        // 后端此刻已进入已安装状态：刷新入口状态，避免跳转登录入口时
        // AuthContext 仍按「未安装」把页面强制弹回安装向导
        refreshEntry();
        // 提交成功后进入安装执行阶段并轮询进度
        setInstalling(true);
        startPolling();
        return true;
      } catch (err) {
        setInstallError(reportError(err, "系统安装"));
        return false;
      } finally {
        setLoading(false);
      }
    },
    [refreshEntry, startPolling],
  );

  return {
    loading,
    installing,
    progress,
    progressInfo,
    installError,
    finished,
    loginPath,
    setInstallError,
    submitAdmin,
  };
}
