/** 应用安装向导数据逻辑：详情加载、编排生成、安装提交（自定义取值见 useInstallExtras）。 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Form, message } from "antd";
import { applyStoreApp, getStoreAppDetail, planStoreApp } from "@/api/store";
import type { DatabaseOption } from "@/types/database/response";
import type {
  StoreAppItem,
  StorePlanDatabase,
  StorePlanMount,
} from "@/types/store/response";
import type { StoreApplyDatabaseInput } from "@/types/store/request";
import { reportError } from "@/utils/error";
import {
  buildInitialValues,
  groupOptions,
  normalizeSubmitValues,
} from "@/views/Store/DynamicOptionForm";
import { useInstallExtras } from "./useInstallExtras";
import { STEP_COMPOSE, STEP_PARAMS, STEP_PROGRESS } from "./installSteps";
import type { TaskItem } from "@/types/task/response";
import { loadDatabaseDefaults } from "./installDatabaseDefaults";
import { DATABASE_FIELD_KEYS } from "@/views/Store/InstallDatabaseSection";
import {
  isComposeUntouched,
  stripComposeNotice,
  withComposeNotice,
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
  /** 第二步展示的编排文件（首行说明 + 内容），编辑模式下即用户输入 */
  const [compose, setCompose] = useState("");
  /** 按第一步参数生成的编排文件，用于「是否已修改」判定与恢复 */
  const [generated, setGenerated] = useState("");
  const [editing, setEditing] = useState(false);
  const [warnings, setWarnings] = useState<string[]>([]);
  /** 安装前会调整属主的挂载目录 */
  const [mounts, setMounts] = useState<StorePlanMount[]>([]);
  /** 安装计划返回的数据库关联概要（应用声明 [database] 且已选实例时展示） */
  const [planDatabase, setPlanDatabase] = useState<StorePlanDatabase | null>(
    null,
  );
  /** 「数据库管理」实例下拉项（应用声明 [database] 时加载） */
  const [dbInstances, setDbInstances] = useState<DatabaseOption[]>([]);
  const [dbLoading, setDbLoading] = useState(false);
  /** 统一规范下将落盘的明文变量文件（.env）路径与内容 */
  const [envFile, setEnvFile] = useState("");
  const [envExample, setEnvExample] = useState("");
  const [envContent, setEnvContent] = useState("");
  const [planning, setPlanning] = useState(false);
  const [executing, setExecuting] = useState(false);
  /** 后台安装任务 ID（apply 返回后进入进度步轮询） */
  const [taskId, setTaskId] = useState("");
  const [autoStart, setAutoStart] = useState(true);
  /** 选中的版本类型（渠道），缺省取应用缺省渠道 */
  const [channel, setChannel] = useState("");
  /** 上次生成编排所用的参数签名；参数未变时再次「预览」不重新生成，保留手工编辑 */
  const lastPlanSignature = useRef("");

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
        // 应用声明了数据库需求：填充关联表单默认值并拉取可选实例
        if (data.database) {
          loadDatabaseDefaults({
            ident: data.ident,
            dbName: data.database.name || data.ident,
            required: !!data.database.required,
            types: data.database.types,
            form,
            onInstances: setDbInstances,
            onLoading: setDbLoading,
          });
        }
      })
      .catch((err) => message.error(reportError(err, "读取应用详情失败")));
    setStep(STEP_PARAMS);
    setTaskId("");
    setCompose("");
    setGenerated("");
    setEditing(false);
    setWarnings([]);
    setMounts([]);
    setPlanDatabase(null);
    setDbInstances([]);
    setEnvFile("");
    setEnvExample("");
    setEnvContent("");
    lastPlanSignature.current = "";
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, app]);

  const advancedGroups = useMemo(
    () => groupOptions(detail?.options || [], true),
    [detail],
  );

  /** 可选版本类型（渠道）；单渠道时也展示，便于确认将要安装的类型 */
  const channelList = useMemo(() => detail?.channel_list || [], [detail]);

  /** 收集提交数据：动态参数键值 + 数据库关联信息（DB_* 字段从参数中拆出） */
  const collectSubmit = useCallback(async () => {
    const raw = normalizeSubmitValues(await form.validateFields());
    const values: Record<string, string> = {};
    for (const [key, value] of Object.entries(raw)) {
      if (!(DATABASE_FIELD_KEYS as readonly string[]).includes(key)) {
        values[key] = value;
      }
    }
    let database: StoreApplyDatabaseInput | undefined;
    if (
      detail?.database &&
      (detail.database.required || raw.db_use_external === "true")
    ) {
      database = {
        instance_id: Number(raw.db_instance_id),
        name: raw.db_name ?? "",
        username: raw.db_username ?? "",
        password: raw.db_password ?? "",
      };
    }
    return {
      values,
      database,
      customOptions: customKeys,
      extraEnv: normalizeExtraEnv(),
    };
  }, [form, detail, customKeys, normalizeExtraEnv]);

  /** 按第一步参数重新生成编排文件（第二步的展示内容与提交内容都以此为准） */
  const refreshCompose = useCallback(
    async (
      values: Record<string, string>,
      database?: StoreApplyDatabaseInput,
    ) => {
      if (!detail) {
        return false;
      }
      const result = await planStoreApp(
        detail.id,
        values,
        channel,
        undefined,
        database,
        customKeys,
        normalizeExtraEnv(),
      );
      const text = withComposeNotice(
        result.compose ||
          "# 该应用未提供 compose 模板，安装后可在此手工补充编排文件",
      );
      setGenerated(text);
      setCompose(text);
      setWarnings(result.warnings || []);
      setMounts(result.mounts || []);
      setPlanDatabase(result.database ?? null);
      setEnvFile(result.env_file || "");
      setEnvExample(result.example_file || "");
      setEnvContent(result.env_content || "");
      setEditing(false);
      return true;
    },
    [detail, channel, customKeys, normalizeExtraEnv],
  );

  /** 第 1 步「预览编排」/「下一步」：参数与上次一致时直接进入第 2 步（保留手工编辑），否则重新生成 */
  const handlePreview = useCallback(async () => {
    if (!detail) {
      return;
    }
    setPlanning(true);
    try {
      const { values, database, customOptions, extraEnv } =
        await collectSubmit();
      const signature = JSON.stringify({
        values,
        database,
        channel,
        customOptions,
        extraEnv,
      });
      if (generated && signature === lastPlanSignature.current) {
        setStep(STEP_COMPOSE);
        return;
      }
      lastPlanSignature.current = signature;
      await refreshCompose(values, database);
      setStep(STEP_COMPOSE);
    } catch (err) {
      message.error(reportError(err, "生成安装计划失败"));
    } finally {
      setPlanning(false);
    }
  }, [detail, refreshCompose, collectSubmit, channel, generated]);

  /** 回到第 1 步：已填参数、渠道与编排内容（含手工编辑）全部保留，仅切换步骤 */
  const handleBackStep = useCallback(() => {
    setStep(STEP_PARAMS);
  }, []);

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
      const { values, database } = await collectSubmit();
      const override = isComposeUntouched(compose, generated)
        ? undefined
        : stripComposeNotice(compose);
      const result = await applyStoreApp(detail.id, {
        values,
        execute: true,
        auto_start: autoStart,
        channel,
        compose: override,
        database,
        custom_options: customKeys,
        extra_env: normalizeExtraEnv(),
      });
      // 后台任务模式：创建即返回 task_id，安装过程不再阻塞 HTTP 请求，
      // 前端切到进度步轮询任务详情（实时步骤 / 进度 / 日志）
      if (result.task_id) {
        setTaskId(result.task_id);
        setStep(STEP_PROGRESS);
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

  /** 后台安装任务成功 */
  const handleTaskSuccess = useCallback(
    (_task: TaskItem) => {
      message.success("安装成功，容器已启动");
      onInstalled();
    },
    [onInstalled],
  );

  /** 后台安装任务失败 / 取消 */
  const handleTaskFail = useCallback((task: TaskItem) => {
    message.error(task.error_msg || "安装失败，详见任务日志");
  }, []);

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
    planDatabase,
    dbInstances,
    dbLoading,
    envFile,
    envExample,
    envContent,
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
