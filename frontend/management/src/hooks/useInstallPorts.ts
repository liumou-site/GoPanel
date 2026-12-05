/**
 * 安装向导端口与防火墙开放状态逻辑（参考 1Panel 安装表单的 allowPort）：
 *  行数据以应用 [[ports]] 声明回填，宿主机端口统一在此编辑（界面显示参数
 *  当前值，${VAR} 引用的写回逻辑见 InstallPortSection）；每行一个「同步开放
 *  防火墙」开关，初始勾选状态取应用商店 → 商店设置；提交时过滤宿主机端口为空的行。
 *  Docker 安装支持删除端口行：提交保留容器端口，后端据此从编排文件移除对应映射。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { getStoreSettings } from "@/api/store_settings";
import type { StoreApplyPortInput } from "@/types/store/request";
import type { StorePort } from "@/types/store/options";
import type { PortInputRow } from "@/views/Store/InstallPortSection";

export function useInstallPorts() {
  const [portRows, setPortRows] = useState<PortInputRow[]>([]);
  // 商店设置的默认值异步载入；未返回前沿用安装向导历史默认值
  const defaultsRef = useRef({
    createUpstream: false,
    createBackendNode: false,
    openFirewall: true,
  });

  useEffect(() => {
    let cancelled = false;
    getStoreSettings()
      .then((cfg) => {
        if (!cancelled) {
          defaultsRef.current = {
            createUpstream: cfg.default_create_upstream,
            createBackendNode: cfg.default_create_backend_node,
            openFirewall: cfg.default_open_firewall,
          };
        }
      })
      .catch(() => {
        // 设置接口不可用时保持内置默认，不阻断安装向导
      });
    return () => {
      cancelled = true;
    };
  }, []);

  /** 用应用声明的端口回填默认行（勾选状态取商店设置） */
  const loadPortDefaults = useCallback((ports?: StorePort[]) => {
    const { createUpstream, createBackendNode, openFirewall } =
      defaultsRef.current;
    setPortRows(
      (ports || []).map((p) => ({
        host: p.host,
        container: p.container,
        protocol: p.protocol || "tcp",
        type: p.type || "tcp",
        description: p.description || "",
        openFirewall,
        createUpstream,
        createBackendNode,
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
        container: r.container.trim(),
        protocol: r.protocol.trim() || "tcp",
        open_firewall: r.openFirewall,
        create_upstream: r.createUpstream,
        create_backend_node: r.createBackendNode,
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
