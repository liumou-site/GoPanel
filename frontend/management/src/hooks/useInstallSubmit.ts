/**
 * 安装向导提交动作：参数收集（collectSubmit）、计划预览（handlePreview）与
 * 安装提交（handleApply）——自 useInstallDrawer 拆分，向导状态由调用方装配传入。
 */
import { useCallback, useRef } from "react";
import { message } from "antd";
import { reportError } from "@/utils/error";
import { STEP_COMPOSE, STEP_NETWORK, STEP_PARAMS } from "./installSteps";
import { installPlanSignature } from "./installSubmitPlan";
import { collectInstallSubmit } from "./installCollectSubmit";
import type { UseInstallSubmitOptions } from "./installSubmitTypes";
import { useInstallApply } from "./useInstallApply";

export function useInstallSubmit(opts: UseInstallSubmitOptions) {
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
  /** 上一次成功生成计划时使用的容器网络：网络变了必须重新生成计划 */
  const lastPlanNetwork = useRef("");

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
  const collectSubmit = useCallback(
    () =>
      collectInstallSubmit({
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
      }),
    [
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
    ],
  );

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
      lastPlanNetwork.current = submit.network;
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

  /**
   * 第 2 步「下一步」：容器网络是编排内容的一部分（自定义网络会以 external
   * 接入全部服务），网络一改就与前一次计划的签名不一致，必须按新网络重新
   * 生成计划并刷新签名，否则第 3 步提交会被签名校验拦回第 1 步。
   */
  const handleNetworkNext = useCallback(async () => {
    if (!detailMatchesApp()) {
      return;
    }
    setPlanning(true);
    const seq = ++previewSeq.current;
    try {
      const submit = await collectSubmit();
      if (
        generated &&
        lastPlanSignature.current &&
        submit.network === lastPlanNetwork.current
      ) {
        setStep(STEP_COMPOSE);
        return;
      }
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
      lastPlanNetwork.current = submit.network;
      lastPlanSignature.current = installPlanSignature(submit, {
        channel,
        version,
        installType,
        permissionsConfirmed,
        network: submit.network,
      });
      setStep(STEP_COMPOSE);
    } catch (err) {
      if (seq === previewSeq.current) {
        lastPlanSignature.current = "";
        message.error(reportError(err, "生成安装计划失败"));
      }
    } finally {
      if (seq === previewSeq.current) {
        setPlanning(false);
      }
    }
  }, [
    detailMatchesApp,
    collectSubmit,
    generated,
    refreshCompose,
    permissionsConfirmed,
    installType,
    version,
    channel,
    setPlanning,
    setStep,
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

  return {
    collectSubmit,
    handlePreview,
    handleNetworkNext,
    handleBackStep,
    handleApply,
  };
}
