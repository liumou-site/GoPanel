/**
 * 安装向导端口与防火墙开放状态逻辑（参考 1Panel 安装表单的 allowPort）：
 *  行数据以应用 [[ports]] 声明回填，宿主机端口统一在此编辑（界面显示参数
 *  当前值，${VAR} 引用的写回逻辑见 InstallPortSection）；每行一个「同步开放
 *  防火墙」开关；提交时过滤宿主机端口为空的行。
 */
import { useCallback, useState } from "react";
import type { StoreApplyPortInput } from "@/types/store/request";
import type { StorePort } from "@/types/store/options";
import type { PortInputRow } from "@/views/Store/InstallPortSection";

export function useInstallPorts() {
  const [portRows, setPortRows] = useState<PortInputRow[]>([]);

  /** 用应用声明的端口回填默认行（宿主机端口可改，防火墙默认放行） */
  const loadPortDefaults = useCallback((ports?: StorePort[]) => {
    setPortRows(
      (ports || []).map((p) => ({
        host: p.host,
        container: p.container,
        protocol: p.protocol || "tcp",
        type: p.type || "tcp",
        openFirewall: true,
        createUpstream: false,
        fromSpec: true,
      })),
    );
  }, []);

  /** 收集提交：过滤宿主机端口为空的行 */
  const collectPorts = useCallback((): StoreApplyPortInput[] => {
    return portRows
      .filter((r) => r.host.trim())
      .map((r) => ({
        host: r.host.trim(),
        protocol: r.protocol.trim() || "tcp",
        open_firewall: r.openFirewall,
        create_upstream: r.createUpstream,
      }));
  }, [portRows]);

  /** 打开 / 关闭安装向导时重置行数据 */
  const resetPorts = useCallback(() => setPortRows([]), []);

  return {
    portRows,
    setPortRows,
    loadPortDefaults,
    collectPorts,
    resetPorts,
  };
}
