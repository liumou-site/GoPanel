/** 应用安装向导数据逻辑：详情加载、编排生成、安装提交
 * （自定义取值见 useInstallExtras，数据库关联见 useInstallDatabase）。 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Form, message } from "antd";
import { applyStoreApp, getStoreAppDetail } from "@/api/store";
import type { StoreAppItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import {
  buildInitialValues,
  groupOptions,
  normalizeSubmitValues,
} from "@/views/Store/DynamicOptionForm";
import { useInstallExtras } from "./useInstallExtras";
import { useInstallDatabase } from "./useInstallDatabase";
import { useInstallMounts } from "./useInstallMounts";
import { useInstallPermissions } from "./useInstallPermissions";
import { useInstallPorts } from "./useInstallPorts";
import { useInstallPlan } from "./useInstallPlan";
import { useInstallTask } from "./useInstallTask";
import { STEP_COMPOSE, STEP_PARAMS, STEP_PROGRESS } from "./installSteps";
import { isDatabaseFieldKey } from "@/views/Store/InstallDatabaseSection";
import {
  isComposeUntouched,
  stripComposeNotice,
} from "@/views/Store/installCompose";

export function useInstallDrawer(
  app: StoreAppItem | null,
  open: boolean,
  onInstalled: () => void,
) {
  const [form] = Form.useForm();
  const installExtras = useInstallExtras();
  const { customKeys, normalizeExtraEnv } = installExtras;
  const [detail, setDetail] = useState<StoreAppItem | null>(null);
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
  const { taskId, setTaskId, handleTaskSuccess, handleTaskFail } =
    useInstallTask(onInstalled);
  const [autoStart, setAutoStart] = useState(true);
  const { permissionsConfirmed, setPermissionsConfirmed } =
    useInstallPermissions();
  const [channel, setChannel] = useState("");
  const lastPlanSignature = useRef("");

  /** 编排文件与计划状态：生成的 compose / 编辑态 / 环境变量 / 挂载计划 */
  const {
    compose,
    setCompose,
    generated,
    editing,
    setEditing,
    warnings,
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
  );

  useEffect(() => {
    if (!open || !app) {
      return;
    }
    getStoreAppDetail(app.id)
      .then((data) => {
        setDetail(data);
        setChannel(data.channel || "");
        form.resetFields();
        form.setFieldsValue(buildInitialValues(data.options || []));
        // 挂载配置：宿主机路径 / 容器路径 / 属主属组以应用声明回填，用户可修改或新增
        loadMountDefaults(data.volumes);
        // 端口与防火墙：以应用声明回填，防火墙默认放行；特殊权限确认每次重置
        loadPortDefaults(data.ports);
        setPermissionsConfirmed(false);
        // 应用声明了数据库需求：按组填充关联表单默认值并拉取可选实例
        if (data.databases && data.databases.length > 0) {
          loadDatabaseFormDefaults(data.ident, data.databases);
        }
      })
      .catch((err) => message.error(reportError(err, "读取应用详情失败")));
    setStep(STEP_PARAMS);
    setTaskId("");
    resetPlan();
    resetMounts();
    resetPorts();
    resetDatabases();
    lastPlanSignature.current = "";
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, app]);

  const advancedGroups = useMemo(
    () => groupOptions(detail?.options || [], true),
    [detail],
  );

  const channelList = useMemo(() => detail?.channel_list || [], [detail]);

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
    };
  }, [
    form,
    collectDatabases,
    customKeys,
    normalizeExtraEnv,
    collectMounts,
    collectPorts,
    permissionsConfirmed,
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
      );
      setStep(STEP_COMPOSE);
    } catch (err) {
      message.error(reportError(err, "生成安装计划失败"));
    } finally {
      setPlanning(false);
    }
  }, [detail, refreshCompose, collectSubmit, channel, generated]);

  /** 回到第 1 步：已填参数、渠道与编排内容（含手工编辑）全部保留，仅切换步骤 */
  const handleBackStep = useCallback(() => setStep(STEP_PARAMS), []);

  /** 第 2 步提交安装：内容为空时给出手工兜底提示 */
  const handleApply = useCallback(async () => {
    if (!detail) {
      return;
    }
    if (!compose.trim()) {
      message.error("编排文件内容不能为空");
      return;
    }
    setExecuting(true);
    try {
      const { values, databases, mounts, ports } = await collectSubmit();
      const override = isComposeUntouched(compose, generated)
        ? undefined
        : stripComposeNotice(compose);
      const result = await applyStoreApp(detail.id, {
        values,
        execute: true,
        auto_start: autoStart,
        channel,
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
          ? "安装完成，容器已启动"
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
    customKeys,
    normalizeExtraEnv,
    collectSubmit,
    autoStart,
    channel,
    onInstalled,
  ]);

  return {
    form,
    detail,
    step,
    compose,
    setCompose,
    generated,
    editing,
    setEditing,
    warnings,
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
    ...installExtras,
    advancedGroups,
    channelList,
    handlePreview,
    handleBackStep,
    handleApply,
    taskId,
    handleTaskSuccess,
    handleTaskFail,
  };
}
