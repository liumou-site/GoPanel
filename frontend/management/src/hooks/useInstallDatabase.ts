/** 安装向导数据库关联数据逻辑：实例列表、按组收集提交、关联概要（自 useInstallDrawer 拆分） */
import { useCallback, useState } from "react";
import type { FormInstance } from "antd";
import type { DatabaseOption } from "@/types/database/response";
import type { StoreAppItem, StorePlanDatabase } from "@/types/store/response";
import type { StoreAppDatabase } from "@/types/store/options";
import type { StoreApplyDatabaseInput } from "@/types/store/request";
import { loadDatabaseDefaults } from "./installDatabaseDefaults";
import {
  dbFieldKey,
  parseDatabaseFieldKey,
} from "@/views/Store/InstallDatabaseSection";

/** 安装向导数据库关联（[[databases]] 多组）的数据逻辑 */
export function useInstallDatabase(
  detail: StoreAppItem | null,
  form: FormInstance,
) {
  /** 安装计划返回的关联概要（声明了关联且已选实例时展示，按组排列） */
  const [planDatabases, setPlanDatabases] = useState<StorePlanDatabase[]>([]);
  /** 「数据库管理」实例下拉项（应用声明了关联时加载） */
  const [dbInstances, setDbInstances] = useState<DatabaseOption[]>([]);
  const [dbLoading, setDbLoading] = useState(false);

  /** 打开向导 / 重新加载详情时重置 */
  const reset = useCallback(() => {
    setPlanDatabases([]);
    setDbInstances([]);
    setDbLoading(false);
  }, []);

  /** 应用声明了关联需求：按组填充关联表单默认值并拉取可选实例 */
  const loadDefaults = useCallback(
    (ident: string, databases: StoreAppDatabase[]) => {
      loadDatabaseDefaults({
        ident,
        databases,
        form,
        onInstances: setDbInstances,
        onLoading: setDbLoading,
      });
    },
    [form],
  );

  /** 按组收集关联条目：required 或勾选「使用外部数据库」的组才提交
   * （raw 为表单校验后的键值，db_<i>_* 字段在此拆出，普通参数留在 values） */
  const collectDatabases = useCallback(
    (raw: Record<string, string>): StoreApplyDatabaseInput[] => {
      const databases: StoreApplyDatabaseInput[] = [];
      for (const [key, value] of Object.entries(raw)) {
        const parsed = parseDatabaseFieldKey(key);
        if (!parsed) {
          continue;
        }
        const group = detail?.databases?.[parsed.index];
        if (!group) {
          continue;
        }
        if (
          parsed.field === "instance_id" &&
          (group.required ||
            raw[dbFieldKey(parsed.index, "use_external")] === "true")
        ) {
          databases.push({
            index: parsed.index,
            instance_id: Number(value),
            name: raw[dbFieldKey(parsed.index, "name")] ?? "",
            username: raw[dbFieldKey(parsed.index, "username")] ?? "",
            password: raw[dbFieldKey(parsed.index, "password")] ?? "",
          });
        }
      }
      return databases;
    },
    [detail],
  );

  return {
    planDatabases,
    setPlanDatabases,
    dbInstances,
    dbLoading,
    reset,
    loadDefaults,
    collectDatabases,
  };
}
