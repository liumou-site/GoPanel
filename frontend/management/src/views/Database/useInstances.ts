/** 实例下拉选择 hook：按类型加载实例选项并维护选中项 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { listDatabaseOptions } from "@/api/database";
import { reportError } from "@/utils/error";
import type { DatabaseOption, DatabaseType } from "@/types/database/response";

export function useInstances(type?: DatabaseType) {
  const [options, setOptions] = useState<DatabaseOption[]>([]);
  const [selected, setSelected] = useState<string | undefined>();
  const [loading, setLoading] = useState(false);

  const reload = useCallback(async () => {
    setLoading(true);
    console.info("[GoPanel][Database] 加载实例选项", { type });
    try {
      const rows = await listDatabaseOptions(type);
      console.info("[GoPanel][Database] 实例选项加载完成", {
        type,
        count: rows.length,
        names: rows.map((r) => r.name),
      });
      setOptions(rows);
      // 选中项失效时自动回退到第一个
      setSelected((cur) => {
        if (cur && rows.some((r) => r.uuid === cur)) return cur;
        return rows.length > 0 ? rows[0].uuid : undefined;
      });
    } catch (err) {
      // 接口失败时记录完整错误（含 request_id），页面下拉框保持空态不崩溃
      reportError(err, "加载实例选项失败");
    } finally {
      setLoading(false);
    }
  }, [type]);

  useEffect(() => {
    reload();
  }, [reload]);

  const selectedOption = useMemo(
    () => options.find((o) => o.uuid === selected),
    [options, selected],
  );

  return {
    options,
    selected,
    setSelected,
    selectedOption,
    loading,
    reload,
  };
}
