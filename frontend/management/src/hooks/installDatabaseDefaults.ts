/** 应用安装向导 — 数据库关联默认值与实例列表加载（自 useInstallDrawer 拆分） */
import { message } from "antd";
import type { FormInstance } from "antd";
import { listDatabaseOptions } from "@/api/database";
import { reportError } from "@/utils/error";
import { randomSecret } from "@/utils/secret";
import type { DatabaseOption } from "@/types/database/response";
import {
  filterDatabaseInstances,
  randomDBUsername,
} from "@/views/Store/InstallDatabaseSection";

interface LoadParams {
  /** 应用标识（生成缺省账号） */
  ident: string;
  /** 缺省库名（应用声明的库名，缺省回退应用标识） */
  dbName: string;
  /** 应用是否强制要求关联数据库 */
  required: boolean;
  /** 应用声明的数据库类型列表 */
  types: string[];
  /** 安装表单实例 */
  form: FormInstance;
  /** 实例下拉项回写 */
  onInstances: (rows: DatabaseOption[]) => void;
  /** 加载状态回写 */
  onLoading: (loading: boolean) => void;
}

/** 填充数据库关联表单默认值并拉取「数据库管理」可选实例 */
export function loadDatabaseDefaults(p: LoadParams) {
  p.form.setFieldsValue({
    db_use_external: p.required,
    db_name: p.dbName,
    db_username: randomDBUsername(p.ident),
    db_password: randomSecret(16),
  });
  p.onLoading(true);
  listDatabaseOptions()
    .then((rows) => {
      p.onInstances(rows || []);
      const matched = filterDatabaseInstances(p.types, rows || []);
      // 缺省选中第一个可用实例（用户尚未手动选择时）
      if (matched.length > 0 && !p.form.getFieldValue("db_instance_id")) {
        p.form.setFieldValue("db_instance_id", matched[0].id);
      }
    })
    .catch((err) => message.error(reportError(err, "读取数据库实例列表失败")))
    .finally(() => p.onLoading(false));
}
