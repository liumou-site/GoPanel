/** 安装提交数据收集：参数键值 + 端口 + 挂载 + 数据库关联 + 权限确认。 */
import type { FormInstance } from "antd";
import type { StoreAppItem } from "@/types/store/response";
import type {
  StoreApplyDatabaseInput,
  StoreApplyPortInput,
  StoreEnvVarInput,
  StoreMountInput,
} from "@/types/store/request";
import { normalizeSubmitValues } from "@/views/Store/DynamicOptionForm";
import { isDatabaseFieldKey } from "@/views/Store/InstallDatabaseSection";
import type { InstallSubmitData } from "./installSubmitPlan";

export interface CollectSubmitOptions {
  form: FormInstance;
  detail: StoreAppItem | null;
  installType: string;
  network: string;
  version: string;
  permissionsConfirmed: boolean;
  customKeys: string[];
  normalizeExtraEnv: () => StoreEnvVarInput[];
  collectMounts: () => StoreMountInput[];
  collectPorts: () => StoreApplyPortInput[];
  collectDatabases: (raw: Record<string, string>) => StoreApplyDatabaseInput[];
}

/** 按当前表单与向导状态收集一份可直接提交的安装数据。 */
export async function collectInstallSubmit(
  opts: CollectSubmitOptions,
): Promise<InstallSubmitData> {
  const {
    form,
    detail,
    installType,
    network,
    version,
    permissionsConfirmed,
    customKeys,
    normalizeExtraEnv,
    collectMounts,
    collectPorts,
    collectDatabases,
  } = opts;
  const deployType = installType || detail?.type || "docker";
  const binaryInstall = deployType === "binary";
  // validateFields 只返回已注册字段；port 类型参数的输入控件统一在
  // 「端口与防火墙」区（值经 setFieldValue 写入 store），此处用
  // getFieldsValue(true) 补齐未注册键，避免 .env 漏写端口变量
  const raw = normalizeSubmitValues({
    ...form.getFieldsValue(true),
    ...(await form.validateFields()),
  });
  const values: Record<string, string> = {};
  for (const [key, value] of Object.entries(raw)) {
    if (!isDatabaseFieldKey(key)) {
      values[key] = value;
    }
  }
  return {
    values,
    // 挂载与数据库关联只属于 Docker 编排；二进制安装不携带这些无效配置
    mounts: binaryInstall ? [] : collectMounts(),
    ports: collectPorts(),
    databases: binaryInstall ? [] : collectDatabases(raw),
    customOptions: customKeys,
    extraEnv: normalizeExtraEnv(),
    permissionsConfirmed,
    /** 选定的平台版本 tag（空 = 后端取平台最新 tag / 回退应用注册版本） */
    version,
    /** 安装向导选择的容器网络（空 = 引擎默认网络）；binary / package 不携带 */
    network: deployType === "docker" ? network : "",
  };
}
