/**
 * 安装向导提交动作：参数收集（collectSubmit）、计划预览（handlePreview）与
 * 安装提交（handleApply）——自 useInstallDrawer 拆分，向导状态由调用方装配传入。
 */
import { useCallback, useRef } from "react";
import type { FormInstance } from "antd";
import { message } from "antd";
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
import { reportError } from "@/utils/error";
import { normalizeSubmitValues } from "@/views/Store/DynamicOptionForm";
import { isDatabaseFieldKey } from "@/views/Store/InstallDatabaseSection";
import { STEP_COMPOSE, STEP_NETWORK, STEP_PARAMS } from "./installSteps";
import { useInstallApply } from "./useInstallApply";
import type { InstallSubmitData } from "./installSubmitPlan";

export function useInstallSubmit(opts: {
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
}) {
  const {
    form,
    detail,
    appId,
    installType,
    channel,
    version,
    network,
    compose,
    generated,
    binaryPlan,
    packagePlan,
    portConflicts,
    autoStart,
    permissionsConfirmed,
    customKeys,
    normalizeExtraEnv,
    collectMounts,
    collectPorts,
    collectDatabases,
    refreshCompose,
    setPlanning,
    setExecuting,
    setStep,
    setTaskId,
    onInstalled,
    lastPlanSignature,
  } = opts;

  // 预览请求序号：连续点击/参数快速变化时，旧响应不得改写新计划签名。
  const previewSeq = useRef(0);

  /** 当前 detail 是否属于抽屉正在打开的应用（防止串应用安装）。 */
  const detailMatchesApp = useCallback(() => {
    if (!detail) return false;
    if (appId && detail.id !== appId) {
      message.error("应用详情已变化，请重新打开安装向导");
      return false;
    }
    return true;
  }, [appId, detail]);

  /** 收集提交数据：参数键值 + 数据库关联 + 端口 + 权限确认 */
  const collectSubmit = useCallback(async (): Promise<InstallSubmitData> => {
    const binaryInstall =
      (installType || detail?.type || "docker") === "binary";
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
      network:
        (installType || detail?.type || "docker") === "docker" ? network : "",
    };
  }, [
    form,
    detail,
    installType,
    network,
    collectDatabases,
    customKeys,
    normalizeExtraEnv,
    collectMounts,
    collectPorts,
    permissionsConfirmed,
    version,
  ]);

  const handlePreview = useCallback(async () => {
    if (!detailMatchesApp()) {
      return;
    }
    const seq = ++previewSeq.current;
    setPlanning(true);
    try {
      const submit = await collectSubmit();
      const containerInstall =
        (installType || detail?.type || "docker") === "docker";
      const signature = JSON.stringify({
        values: submit.values,
        databases: submit.databases,
        mounts: submit.mounts,
        ports: submit.ports,
        channel,
        version,
        type: installType,
        customOptions: submit.customOptions,
        extraEnv: submit.extraEnv,
        permissionsConfirmed,
        network: submit.network,
      });
      if (generated && signature === lastPlanSignature.current) {
        setStep(containerInstall ? STEP_NETWORK : STEP_COMPOSE);
        return;
      }
      // 关键：签名只在 refreshCompose 成功后才落定。失败时清空，保证
      // 用户用同一组参数重试时一定会重新请求，而不是复用旧 generated。
      const ok = await refreshCompose(
        submit.values,
        submit.databases,
        submit.ports,
        permissionsConfirmed,
        installType,
        version,
        submit.network,
      );
      if (seq !== previewSeq.current) {
        return;
      }
      if (!ok) {
        lastPlanSignature.current = "";
        return;
      }
      lastPlanSignature.current = signature;
      // Docker 应用进入独立的「选择网络」步骤；binary / package 直接确认部署
      setStep(containerInstall ? STEP_NETWORK : STEP_COMPOSE);
    } catch (err) {
      if (seq === previewSeq.current) {
        lastPlanSignature.current = "";
        message.error(reportError(err, "生成安装计划失败"));
      }
    } finally {
      setPlanning(false);
    }
  }, [
    detail,
    detailMatchesApp,
    refreshCompose,
    collectSubmit,
    channel,
    version,
    network,
    generated,
    installType,
    permissionsConfirmed,
    setPlanning,
    setStep,
    lastPlanSignature,
  ]);

  const handleApply = useInstallApply({
    detail,
    appId,
    compose,
    generated,
    binaryPlan,
    packagePlan,
    portConflicts,
    installType,
    channel,
    version,
    network,
    autoStart,
    permissionsConfirmed,
    customKeys,
    normalizeExtraEnv,
    collectSubmit,
    lastPlanSignature,
    detailMatchesApp,
    setExecuting,
    setStep,
    setTaskId,
    onInstalled,
  });

  /** 回到第 1 步：已填参数、渠道与编排内容（含手工编辑）全部保留，仅切换步骤 */
  const handleBackStep = useCallback(() => setStep(STEP_PARAMS), [setStep]);

  return { collectSubmit, handlePreview, handleBackStep, handleApply };
}
