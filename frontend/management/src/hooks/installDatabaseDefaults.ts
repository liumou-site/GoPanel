/** 应用安装向导 — 数据库关联默认值与实例列表加载（自 useInstallDrawer 拆分） */
import { message } from "antd";
import type { FormInstance } from "antd";
import { listDatabaseOptions } from "@/api/database";
import { reportError } from "@/utils/error";
import { randomSecret } from "@/utils/secret";
import type { DatabaseOption } from "@/types/database/response";
import type { StoreAppDatabase } from "@/types/store/options";
import {
  dbFieldKey,
  filterDatabaseInstances,
  randomDBUsername,
} from "@/views/Store/InstallDatabaseSection";

interface LoadParams {
  /** 应用标识（生成缺省账号） */
  ident: string;
  /** 应用声明的数据库关联组列表（[[databases]]，按声明顺序） */
  databases: StoreAppDatabase[];
  /** 安装表单实例 */
  form: FormInstance;
  /** 实例下拉项回写 */
  onInstances: (rows: DatabaseOption[]) => void;
  /** 加载状态回写 */
  onLoading: (loading: boolean) => void;
}

/** 填充数据库关联表单默认值并拉取「数据库管理」可选实例（按组逐组填充） */
export function loadDatabaseDefaults(p: LoadParams) {
  const fields: Record<string, unknown> = {};
  p.databases.forEach((database, index) => {
    fields[dbFieldKey(index, "use_external")] = database.required;
    fields[dbFieldKey(index, "name")] = database.name || p.ident;
    // 应用声明的默认用户名优先（如 ipam-go），未声明才随机生成
    fields[dbFieldKey(index, "username")] =
      database.user || randomDBUsername(p.ident);
    fields[dbFieldKey(index, "password")] = randomSecret(16);
  });
  p.form.setFieldsValue(fields);
  p.onLoading(true);
  listDatabaseOptions()
    .then((rows) => {
      p.onInstances(rows || []);
      // 缺省选中每组第一个可用实例（用户尚未手动选择时）
      p.databases.forEach((database, index) => {
        const key = dbFieldKey(index, "instance_uuid");
        if (p.form.getFieldValue(key)) {
          return;
        }
        const matched = filterDatabaseInstances(database.types, rows || []);
        if (matched.length > 0) {
          p.form.setFieldValue(key, matched[0].uuid);
        }
      });
    })
    .catch((err) => message.error(reportError(err, "读取数据库实例列表失败")))
    .finally(() => p.onLoading(false));
}
