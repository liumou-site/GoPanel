/**
 * 安装向导提交动作：参数收集（collectSubmit）、计划预览（handlePreview）与
 * 安装提交（handleApply）——自 useInstallDrawer 拆分，向导状态由调用方装配传入。
 */
import { useCallback } from "react";
import type { FormInstance } from "antd";
import { message } from "antd";
import { applyStoreApp } from "@/api/store";
import type { StoreAppItem, StorePlanBinary } from "@/types/store/response";
import type {
  StoreApplyDatabaseInput,
  StoreApplyPortInput,
  StoreEnvVarInput,
  StoreMountInput,
} from "@/types/store/request";
import { reportError } from "@/utils/error";
import { normalizeSubmitValues } from "@/views/Store/DynamicOptionForm";
import { isDatabaseFieldKey } from "@/views/Store/InstallDatabaseSection";
import {
  isComposeUntouched,
  stripComposeNotice,
} from "@/views/Store/installCompose";
import { STEP_COMPOSE, STEP_PARAMS, STEP_PROGRESS } from "./installSteps";

export function useInstallSubmit(opts: {
  form: FormInstance;
  detail: StoreAppItem | null;
  installType: string;
  channel: string;
  /** 选定的平台版本 tag（空 = 由后端取平台最新 tag，平台不可用时回退应用注册版本） */
  version: string;
  compose: string;
  generated: string;
  binaryPlan: StorePlanBinary | null;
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
    installType,
    channel,
    version,
    compose,
    generated,
    binaryPlan,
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

  /** 收集提交数据：参数键值 + 数据库关联 + 端口 + 权限确认 */
  const collectSubmit = useCallback(async () => {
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
      mounts: collectMounts(),
      ports: collectPorts(),
      databases: collectDatabases(raw),
      customOptions: customKeys,
      extraEnv: normalizeExtraEnv(),
      permissionsConfirmed,
      /** 选定的平台版本 tag（空 = 后端取平台最新 tag / 回退应用注册版本） */
      version,
    };
  }, [
    form,
    collectDatabases,
    customKeys,
    normalizeExtraEnv,
    collectMounts,
    collectPorts,
    permissionsConfirmed,
    version,
  ]);

  const handlePreview = useCallback(async () => {
    if (!detail) {
      return;
    }
    setPlanning(true);
    try {
      const submit = await collectSubmit();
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
      });
      if (generated && signature === lastPlanSignature.current) {
        setStep(STEP_COMPOSE);
        return;
      }
      lastPlanSignature.current = signature;
      await refreshCompose(
        submit.values,
        submit.databases,
        submit.ports,
        permissionsConfirmed,
        installType,
        version,
      );
      setStep(STEP_COMPOSE);
    } catch (err) {
      message.error(reportError(err, "生成安装计划失败"));
    } finally {
      setPlanning(false);
    }
  }, [
    detail,
    refreshCompose,
    collectSubmit,
    channel,
    version,
    generated,
    installType,
    permissionsConfirmed,
    setPlanning,
    setStep,
    lastPlanSignature,
  ]);

  /** 第 2 步提交安装：docker 类型内容为空时给出手工兜底提示；
   * binary 类型无编排文件，直接提交（安装步骤见后端 store_binary_task.go） */
  const handleApply = useCallback(async () => {
    if (!detail) {
      return;
    }
    if (!binaryPlan && !compose.trim()) {
      message.error("编排文件内容不能为空");
      return;
    }
    // 第二步确认时已检测出端口冲突：此处兜底拦截，避免绕过按钮提交安装
    if (portConflicts.length > 0) {
      message.error(
        `端口占用冲突，请返回第一步修改端口或停止占用服务：${portConflicts.join("；")}`,
      );
      return;
    }
    setExecuting(true);
    try {
      const { values, databases, mounts, ports, version } =
        await collectSubmit();
      const override = isComposeUntouched(compose, generated)
        ? undefined
        : stripComposeNotice(compose);
      const result = await applyStoreApp(detail.id, {
        values,
        execute: true,
        auto_start: autoStart,
        channel,
        version,
        type: installType,
        compose: override,
        databases,
        custom_options: customKeys,
        extra_env: normalizeExtraEnv(),
        mounts,
        ports,
        permissions_confirmed: permissionsConfirmed,
      });
      // 后台任务模式：创建即返回 task_id，安装过程不再阻塞 HTTP 请求。
      // 这里顺手刷一次已安装列表：安装记录已落「安装中」，用户切过去能看到它。
      if (result.task_id) {
        setTaskId(result.task_id);
        setStep(STEP_PROGRESS);
        onInstalled();
        return;
      }
      message.success(
        result.executed
          ? binaryPlan
            ? "安装完成，服务已启动（systemd 管理）"
            : "安装完成，容器已启动"
          : binaryPlan
            ? "文件已落盘（未自动启动），可执行 systemctl start gopanel-服务名 启动"
            : "编排文件已落盘（未自动启动），可手动执行 docker compose -f compose.yaml up -d 启动",
      );
      onInstalled();
    } catch (err) {
      message.error(reportError(err, "安装失败"));
    } finally {
      setExecuting(false);
    }
  }, [
    detail,
    compose,
    generated,
    binaryPlan,
    portConflicts,
    installType,
    customKeys,
    normalizeExtraEnv,
    collectSubmit,
    autoStart,
    channel,
    version,
    onInstalled,
    permissionsConfirmed,
    setExecuting,
    setStep,
    setTaskId,
  ]);

  /** 回到第 1 步：已填参数、渠道与编排内容（含手工编辑）全部保留，仅切换步骤 */
  const handleBackStep = useCallback(() => setStep(STEP_PARAMS), [setStep]);

  return { collectSubmit, handlePreview, handleBackStep, handleApply };
}
