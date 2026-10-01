/**
 * 安装向导「自定义取值」状态：
 * - 自定义版本标签：勾选后 select 参数可脱离枚举自由输入（如 5.7）；
 * - 自定义环境变量：勾选后追加变量行，随安装写入 .env 并注入容器。
 */
import { useCallback, useState } from "react";
import type { StoreEnvVarInput } from "@/types/store/request";

export function useInstallExtras() {
  /** 勾选了「自定义」的 select 参数键（如自定义版本标签） */
  const [customKeys, setCustomKeys] = useState<string[]>([]);
  const toggleCustomKey = useCallback((key: string, enabled: boolean) => {
    setCustomKeys((prev) =>
      enabled
        ? prev.includes(key)
          ? prev
          : [...prev, key]
        : prev.filter((k) => k !== key),
    );
  }, []);
  /** 自定义环境变量开关与行数据 */
  const [extraEnvEnabled, setExtraEnvEnabled] = useState(false);
  const [extraEnvRows, setExtraEnvRows] = useState<
    { name: string; value: string }[]
  >([{ name: "", value: "" }]);

  /** 规范化自定义环境变量：去空名行、去首尾空白 */
  const normalizeExtraEnv = useCallback((): StoreEnvVarInput[] => {
    if (!extraEnvEnabled) return [];
    return extraEnvRows
      .map((r) => ({ name: r.name.trim(), value: r.value }))
      .filter((r) => r.name !== "");
  }, [extraEnvEnabled, extraEnvRows]);

  return {
    customKeys,
    toggleCustomKey,
    extraEnvEnabled,
    setExtraEnvEnabled,
    extraEnvRows,
    setExtraEnvRows,
    normalizeExtraEnv,
  };
}
