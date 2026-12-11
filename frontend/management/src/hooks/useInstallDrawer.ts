/** 应用安装向导状态装配：详情加载、计划状态与提交动作（提交逻辑见 useInstallSubmit） */
import { useMemo, useRef, useState } from "react";
import { Form } from "antd";
import type { StoreAppItem } from "@/types/store/response";
import { groupOptions } from "@/views/Store/DynamicOptionForm";
import { useInstallExtras } from "./useInstallExtras";
import { useInstallLoad } from "./useInstallLoad";
import { useInstallDatabase } from "./useInstallDatabase";
import { useInstallMounts } from "./useInstallMounts";
import { useInstallPermissions } from "./useInstallPermissions";
import { useInstallPorts } from "./useInstallPorts";
import { useInstallPlan } from "./useInstallPlan";
import { useInstallSubmit } from "./useInstallSubmit";
import { useInstallTask } from "./useInstallTask";
import { STEP_PARAMS } from "./installSteps";

export function useInstallDrawer(
  app: StoreAppItem | null,
  open: boolean,
  onInstalled: () => void,
) {
  const [form] = Form.useForm();
  const installExtras = useInstallExtras();
  const { customKeys, normalizeExtraEnv } = installExtras;
  const [detail, setDetail] = useState<StoreAppItem | null>(null);
  /** 本次安装的部署类型：多类型应用由向导第一步选择（单类型应用取主类型） */
  const [installType, setInstallType] = useState("");
  const [step, setStep] = useState(STEP_PARAMS);
  /** 挂载配置文件配置行（宿主机路径可改、可新增、属主属组） */
  const {
    mountRows,
    setMountRows,
    loadMountDefaults,
    collectMounts,
    resetMounts,
  } = useInstallMounts();
  const { portRows, setPortRows, loadPortDefaults, collectPorts, resetPorts } =
    useInstallPorts();
  const installDb = useInstallDatabase(detail, form);
  const {
    planDatabases,
    setPlanDatabases,
    dbInstances,
    dbLoading,
    reset: resetDatabases,
    loadDefaults: loadDatabaseFormDefaults,
    collectDatabases,
  } = installDb;
  const [planning, setPlanning] = useState(false);
  const [executing, setExecuting] = useState(false);
  const [autoStart, setAutoStart] = useState(true);
  const { taskId, setTaskId, handleTaskSuccess, handleTaskFail } =
    useInstallTask(onInstalled, {
      installType,
      appType: detail?.type,
      autoStart,
    });
  const { permissionsConfirmed, setPermissionsConfirmed } =
    useInstallPermissions();
  const [channel, setChannel] = useState("");
  /** 安装向导选择的容器网络（空 = 引擎默认网络），独立「选择网络」步骤维护 */
  const [network, setNetwork] = useState("");
  /** 选定的平台版本 tag（空 = 应用注册版本；列表由 StoreRepoTags 拉取并回填默认值） */
  const [version, setVersion] = useState("");
  const lastPlanSignature = useRef("");

  /** 编排文件与计划状态：生成的 compose / 编辑态 / 环境变量 / 挂载计划 /
   * 二进制应用计划（type = binary 时返回，第二步改展示下载与 systemd 单元） */
  const {
    compose,
    setCompose,
    generated,
    binaryPlan,
    packagePlan,
    editing,
    setEditing,
    warnings,
    portConflicts,
    mounts,
    syncs,
    envFile,
    envExample,
    envContent,
    vars,
    refreshCompose,
    resetPlan,
  } = useInstallPlan(
    detail,
    channel,
    customKeys,
    normalizeExtraEnv,
    collectMounts,
    setPlanDatabases,
    network,
  );

  useInstallLoad({
    app,
    open,
    form,
    setDetail,
    setInstallType,
    setChannel,
    setVersion,
    setStep,
    setTaskId,
    setPermissionsConfirmed,
    setNetwork,
    loadMountDefaults,
    loadPortDefaults,
    loadDatabaseFormDefaults,
    resetPlan,
    resetMounts,
    resetPorts,
    resetDatabases,
    lastPlanSignature,
  });

  const advancedGroups = useMemo(
    () => groupOptions(detail?.options || [], true),
    [detail],
  );

  const channelList = useMemo(() => detail?.channel_list || [], [detail]);

  const { handlePreview, handleNetworkNext, handleBackStep, handleApply } =
    useInstallSubmit({
      form,
      detail,
      appId: app?.id,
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
    });

  return {
    form,
    detail,
    installType,
    setInstallType,
    step,
    setStep,
    network,
    setNetwork,
    compose,
    setCompose,
    generated,
    binaryPlan,
    packagePlan,
    editing,
    setEditing,
    warnings,
    portConflicts,
    mounts,
    syncs,
    mountRows,
    setMountRows,
    portRows,
    setPortRows,
    permissionsConfirmed,
    setPermissionsConfirmed,
    planDatabases,
    dbInstances,
    dbLoading,
    envFile,
    envExample,
    envContent,
    vars,
    planning,
    executing,
    autoStart,
    setAutoStart,
    channel,
    setChannel,
    version,
    setVersion,
    ...installExtras,
    advancedGroups,
    channelList,
    handlePreview,
    handleNetworkNext,
    handleBackStep,
    handleApply,
    taskId,
    handleTaskSuccess,
    handleTaskFail,
  };
}

/** 安装向导完整状态：步骤组件按此类型接收，避免逐项 any / 宽泛对象传递。 */
export type InstallDrawerState = ReturnType<typeof useInstallDrawer>;
