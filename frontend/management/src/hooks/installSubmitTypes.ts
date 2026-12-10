/** 安装向导提交动作（useInstallSubmit）的入参契约。 */
import type { FormInstance } from "antd";
import type {
  StoreAppItem,
  StorePlanBinary,
  StorePlanPackage,
} from "@/types/store/response";
import type {
  StoreApplyDatabaseInput,
  StoreApplyPortInput,
  StoreEnvVarInput,
  StoreMountInput,
} from "@/types/store/request";

export interface UseInstallSubmitOptions {
  form: FormInstance;
  detail: StoreAppItem | null;
  /** 当前抽屉打开的应用 ID：提交前校验 detail 未串到上一个应用 */
  appId?: number;
  installType: string;
  channel: string;
  /** 选定的平台版本 tag（空 = 由后端取平台最新 tag，平台不可用时回退应用注册版本） */
  version: string;
  /** 安装向导选择的容器网络（空 = 引擎默认网络；仅 Docker 应用携带） */
  network: string;
  compose: string;
  generated: string;
  binaryPlan: StorePlanBinary | null;
  packagePlan: StorePlanPackage | null;
  /** 安装计划中的端口冲突：非空时禁止提交安装（需返回第一步修改端口） */
  portConflicts: string[];
  autoStart: boolean;
  permissionsConfirmed: boolean;
  customKeys: string[];
  normalizeExtraEnv: () => StoreEnvVarInput[];
  collectMounts: () => StoreMountInput[];
  collectPorts: () => StoreApplyPortInput[];
  collectDatabases: (raw: Record<string, string>) => StoreApplyDatabaseInput[];
  refreshCompose: (
    values: Record<string, string>,
    databases?: StoreApplyDatabaseInput[],
    ports?: StoreApplyPortInput[],
    permissionsConfirmed?: boolean,
    type?: string,
    version?: string,
    network?: string,
  ) => Promise<boolean>;
  setPlanning: (v: boolean) => void;
  setExecuting: (v: boolean) => void;
  setStep: (s: number) => void;
  setTaskId: (id: string) => void;
  onInstalled: () => void;
  lastPlanSignature: { current: string };
}
