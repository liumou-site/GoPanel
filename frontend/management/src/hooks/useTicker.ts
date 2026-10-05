/**
 * 秒级重渲染触发器
 *
 * 用于把「由后端下发一次、随后按时间自然增长」的字段（开机时长、面板运行时长）
 * 做成本地走秒——后端只需给基数与采集时刻，前端自行推算当前值。
 * 页签切到后台时停止跳动（避免无意义的重渲染），回到前台立即对齐一次。
 */
import { useEffect, useState } from "react";

export function useTicker(intervalMs = 1000): number {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    let timer: number | null = null;

    const start = () => {
      if (timer !== null) return;
      timer = window.setInterval(() => setNow(Date.now()), intervalMs);
    };
    const stop = () => {
      if (timer === null) return;
      window.clearInterval(timer);
      timer = null;
    };
    const onVisible = () => {
      if (document.hidden) {
        stop();
      } else {
        // 回到前台先对齐一次，再恢复跳动
        setNow(Date.now());
        start();
      }
    };

    if (!document.hidden) start();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      stop();
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [intervalMs]);

  return now;
}
