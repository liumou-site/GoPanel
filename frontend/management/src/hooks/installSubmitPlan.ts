/** 安装提交数据与计划签名：预览和正式提交必须使用同一份签名口径。 */
import type {
  StoreApplyDatabaseInput,
  StoreApplyPortInput,
  StoreEnvVarInput,
  StoreMountInput,
} from "@/types/store/request";

export interface InstallSubmitData {
  values: Record<string, string>;
  mounts: StoreMountInput[];
  ports: StoreApplyPortInput[];
  databases: StoreApplyDatabaseInput[];
  customOptions: string[];
  extraEnv: StoreEnvVarInput[];
  permissionsConfirmed: boolean;
  version: string;
  /** 安装向导选择的容器网络（空 = 引擎默认网络） */
  network: string;
}

interface PlanSignatureContext {
  channel: string;
  version: string;
  installType: string;
  permissionsConfirmed: boolean;
  network: string;
}

export function installPlanSignature(
  data: InstallSubmitData,
  ctx: PlanSignatureContext,
): string {
  return JSON.stringify({
    values: data.values,
    databases: data.databases,
    mounts: data.mounts,
    ports: data.ports,
    channel: ctx.channel,
    version: ctx.version,
    type: ctx.installType,
    customOptions: data.customOptions,
    extraEnv: data.extraEnv,
    permissionsConfirmed: ctx.permissionsConfirmed,
    network: ctx.network,
  });
}
