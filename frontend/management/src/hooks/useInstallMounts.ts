/**
 * 安装向导挂载配置状态逻辑：
 *  行数据以应用 [[volumes]] 声明回填（宿主机路径可改、容器路径只读、属主属组），
 *  支持新增额外挂载；提交时过滤未填完的行（宿主机路径与容器路径必须同时存在）。
 */
import { useCallback, useState } from "react";
import type { StoreMountInput } from "@/types/store/request";
import type { StoreMount } from "@/types/store/options";
import type { MountInputRow } from "@/views/Store/InstallMountSection";

export function useInstallMounts() {
  const [mountRows, setMountRows] = useState<MountInputRow[]>([]);

  /** 用应用声明的挂载回填默认行（宿主机路径 / 容器路径 / 属主属组 / 只读标记） */
  const loadMountDefaults = useCallback((volumes?: StoreMount[]) => {
    setMountRows(
      (volumes || []).map((v) => ({
        host: v.host,
        container: v.container,
        uid: v.uid || "",
        gid: v.gid || "",
        read_only: !!v.read_only,
        fromSpec: true,
      })),
    );
  }, []);

  /** 收集提交：过滤未填完的行（宿主机路径与容器路径必须同时存在） */
  const collectMounts = useCallback((): StoreMountInput[] => {
    return mountRows
      .filter((r) => r.host.trim() && r.container.trim())
      .map((r) => ({
        host: r.host.trim(),
        container: r.container.trim(),
        uid: r.uid.trim(),
        gid: r.gid.trim(),
        read_only: r.read_only,
      }));
  }, [mountRows]);

  /** 打开 / 关闭安装向导时重置行数据 */
  const resetMounts = useCallback(() => setMountRows([]), []);

  return {
    mountRows,
    setMountRows,
    loadMountDefaults,
    collectMounts,
    resetMounts,
  };
}
