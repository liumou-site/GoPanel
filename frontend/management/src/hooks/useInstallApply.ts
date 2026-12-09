/** 安装向导第 2 步提交：校验计划签名后调用 applyStoreApp，并处理任务/同步结果。 */
import { useCallback } from "react";
import { message } from "antd";
import { applyStoreApp } from "@/api/store";
import type {
  StoreAppItem,
  StorePlanBinary,
  StorePlanPackage,
} from "@/types/store/response";
import type { StoreEnvVarInput } from "@/types/store/request";
import { reportError } from "@/utils/error";
import {
  isComposeUntouched,
  stripComposeNotice,
} from "@/views/Store/installCompose";
import { STEP_PARAMS, STEP_PROGRESS } from "./installSteps";
import {
  installPlanSignature,
  type InstallSubmitData,
} from "./installSubmitPlan";

interface UseInstallApplyOptions {
  detail: StoreAppItem | null;
  appId?: number;
  compose: string;
  generated: string;
  binaryPlan: StorePlanBinary | null;
  packagePlan: StorePlanPackage | null;
  portConflicts: string[];
  installType: string;
  channel: string;
  version: string;
  /** 安装向导选择的容器网络（空 = 引擎默认网络；仅 Docker 应用携带） */
  network: string;
  autoStart: boolean;
  permissionsConfirmed: boolean;
  customKeys: string[];
  normalizeExtraEnv: () => StoreEnvVarInput[];
  collectSubmit: () => Promise<InstallSubmitData>;
  lastPlanSignature: { current: string };
  detailMatchesApp: () => boolean;
  setExecuting: (v: boolean) => void;
  setStep: (s: number) => void;
  setTaskId: (id: string) => void;
  onInstalled: () => void;
}

export function useInstallApply(opts: UseInstallApplyOptions) {
  const {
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
  } = opts;

  return useCallback(async () => {
    if (!detailMatchesApp() || !detail) {
      return;
    }
    const targetDetail = detail;
    if (!binaryPlan && !packagePlan && !compose.trim()) {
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
      const submit = await collectSubmit();
      const signature = installPlanSignature(submit, {
        channel,
        version,
        installType,
        permissionsConfirmed,
        network,
      });
      // 第二步提交前二次比对：表单参数若在预览后发生变化（或预览失败后
      // 签名被清空），必须回到第一步重新生成计划，不能提交旧 compose。
      if (
        !lastPlanSignature.current ||
        signature !== lastPlanSignature.current
      ) {
        message.error("安装参数已变化，请重新生成安装计划");
        setStep(STEP_PARAMS);
        return;
      }
      const {
        values,
        databases,
        mounts,
        ports,
        version: submitVersion,
      } = submit;
      const override = isComposeUntouched(compose, generated)
        ? undefined
        : stripComposeNotice(compose);
      const result = await applyStoreApp(targetDetail.id, {
        values,
        execute: true,
        auto_start: autoStart,
        channel,
        version: submitVersion,
        type: installType,
        compose: override,
        databases,
        custom_options: customKeys,
        extra_env: normalizeExtraEnv(),
        mounts,
        ports,
        permissions_confirmed: permissionsConfirmed,
        network,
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
            : packagePlan
              ? `安装完成，${packagePlan.service}.service 已启动`
              : "安装完成，容器已启动"
          : binaryPlan
            ? "文件已落盘（未自动启动），可执行 systemctl start gopanel-服务名 启动"
            : packagePlan
              ? `安装包已就绪（未自动启动），可执行 systemctl start ${packagePlan.service}.service 启动`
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
    appId,
    detailMatchesApp,
    compose,
    generated,
    binaryPlan,
    packagePlan,
    portConflicts,
    installType,
    channel,
    version,
    autoStart,
    customKeys,
    normalizeExtraEnv,
    collectSubmit,
    permissionsConfirmed,
    onInstalled,
    lastPlanSignature,
    setExecuting,
    setStep,
    setTaskId,
  ]);
}
