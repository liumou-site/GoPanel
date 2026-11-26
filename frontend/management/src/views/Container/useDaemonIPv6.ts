/**
 * Docker daemon 的 IPv6 状态（供「创建网络」弹窗做前置提示）。
 *
 * 为什么要在创建弹窗里读一次 daemon 配置：
 * 「建 IPv6 网络失败」这条路上，真正的原因（daemon 没开 ipv6）在另一个页面里。
 * 等用户点了创建、拿到一句报错再去找，等于让用户替我们做因果推理 ——
 * 后端已经会在提交前拦下（见 internal/service/container/network_ipv6.go），
 * 这里再提前一步：勾上 IPv6 时就把状态摆在开关旁边。
 *
 * 读不到时**不报错也不阻塞**：可能是面板无权限读 daemon.json，也可能是
 * Docker Desktop 这类配置不在文件里的环境。此时返回 unknown，界面不显示提示，
 * 一切照旧交给后端判定。
 */
import { useEffect, useState } from "react";
import { getDockerDaemonConfig } from "@/api/container";

/** daemon 的 IPv6 可用状态：true 已开启 / false 未开启 / null 未知 */
export type DaemonIPv6State = boolean | null;

export function useDaemonIPv6(): DaemonIPv6State {
  const [enabled, setEnabled] = useState<DaemonIPv6State>(null);

  useEffect(() => {
    let alive = true;
    getDockerDaemonConfig()
      .then((cfg) => {
        if (alive) setEnabled(cfg.ipv6 === true);
      })
      .catch(() => {
        // 读不到就不提示：宁可不显示，也不给一个可能错的结论
        if (alive) setEnabled(null);
      });
    return () => {
      alive = false;
    };
  }, []);

  return enabled;
}
