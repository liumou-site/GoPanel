/**
 * 安装向导第二步编排文件状态：生成的 compose / 编辑态 / 环境变量文件 /
 * 挂载计划与解析后的数据库关联概要，以及按第一步参数重新生成编排
 * （refreshCompose）——与步骤编排、安装提交解耦，收敛状态变更点。
 */
import { useCallback, useRef, useState } from "react";
import { planStoreApp } from "@/api/store";
import type {
  StoreAppItem,
  StorePlanBinary,
  StorePlanPackage,
  StorePlanDatabase,
  StorePlanMount,
  StorePlanSync,
} from "@/types/store/response";
import type {
  StoreApplyDatabaseInput,
  StoreApplyPortInput,
  StoreEnvVarInput,
  StoreMountInput,
} from "@/types/store/request";
import { withComposeNotice } from "@/views/Store/installCompose";

export function useInstallPlan(
  detail: StoreAppItem | null,
  channel: string,
  customKeys: string[],
  normalizeExtraEnv: () => StoreEnvVarInput[],
  collectMounts: () => StoreMountInput[],
  setPlanDatabases: (databases: StorePlanDatabase[]) => void,
  /** 安装向导选择的容器网络（空 = 引擎默认网络） */
  network: string,
) {
  /** 第二步展示的编排文件（首行说明 + 内容），编辑模式下即用户输入 */
  const [compose, setCompose] = useState("");
  /** 按第一步参数生成的编排文件，用于「是否已修改」判定与恢复 */
  const [generated, setGenerated] = useState("");
  /** 二进制应用的安装计划（应用类型 binary 时返回；docker 类型为 null） */
  const [binaryPlan, setBinaryPlan] = useState<StorePlanBinary | null>(null);
  /** 原生包应用的安装计划（应用类型 package 时返回） */
  const [packagePlan, setPackagePlan] = useState<StorePlanPackage | null>(null);
  const [editing, setEditing] = useState(false);
  const [warnings, setWarnings] = useState<string[]>([]);
  /** 宿主机端口冲突（plan 返回）：第二步据此阻断安装，需返回修改端口 */
  const [portConflicts, setPortConflicts] = useState<string[]>([]);
  /** 安装前会调整属主的挂载目录（plan 返回） */
  const [mounts, setMounts] = useState<StorePlanMount[]>([]);
  /** 安装时会从容器补齐的宿主机路径（配置初始化，plan 返回） */
  const [syncs, setSyncs] = useState<StorePlanSync[]>([]);
  /** 统一规范下将落盘的明文变量文件（.env）路径与内容 */
  const [envFile, setEnvFile] = useState("");
  const [envExample, setEnvExample] = useState("");
  const [envContent, setEnvContent] = useState("");
  /** 本次计划的实际变量取值（含渠道镜像 CHANNEL_IMAGE 的最终展开值） */
  const [vars, setVars] = useState<Record<string, string>>({});

  /** 计划请求序号：连续预览/参数快速变化时，旧响应不得覆盖新计划。 */
  const planSeq = useRef(0);

  /** 按第一步参数重新生成编排文件（第二步的展示内容与提交内容都以此为准） */
  const refreshCompose = useCallback(
    async (
      values: Record<string, string>,
      databases?: StoreApplyDatabaseInput[],
      ports?: StoreApplyPortInput[],
      permissionsConfirmed?: boolean,
      /** 部署类型 docker / binary（多类型应用按向导所选传递） */
      type?: string,
      /** 选定的开源版本 tag（空 = 使用商店描述版本） */
      version?: string,
      /** 安装向导选择的容器网络（空 = 引擎默认网络） */
      network?: string,
    ) => {
      if (!detail) {
        return false;
      }
      const seq = ++planSeq.current;
      const result = await planStoreApp(
        detail.id,
        values,
        channel,
        undefined,
        databases,
        customKeys,
        normalizeExtraEnv(),
        collectMounts(),
        ports,
        permissionsConfirmed,
        type,
        version,
        network,
      );
      if (seq !== planSeq.current) {
        return false;
      }
      // 原生包应用：compose 恒为空，第二步展示包名 / 地址 / 包管理器命令
      if (result.package) {
        setPackagePlan(result.package);
        setBinaryPlan(null);
        setCompose("");
        setGenerated("");
        setWarnings(result.warnings || []);
        setPortConflicts(result.port_conflicts || []);
        setMounts(result.mounts || []);
        setSyncs(result.syncs || []);
        setPlanDatabases(result.databases ?? []);
        setEnvFile(result.env_file || "");
        setEnvExample(result.example_file || "");
        setEnvContent(result.env_content || "");
        setVars(result.vars || {});
        setEditing(false);
        return true;
      }
      // 二进制应用：compose 恒为空，第二步展示下载 / 解压 / systemd 单元计划
      if (result.binary) {
        setBinaryPlan(result.binary);
        setCompose("");
        setGenerated("");
        setWarnings(result.warnings || []);
        setPortConflicts(result.port_conflicts || []);
        setMounts(result.mounts || []);
        setSyncs(result.syncs || []);
        setPlanDatabases(result.databases ?? []);
        setEnvFile(result.env_file || "");
        setEnvExample(result.example_file || "");
        setEnvContent(result.env_content || "");
        setVars(result.vars || {});
        setEditing(false);
        return true;
      }
      setBinaryPlan(null);
      setPackagePlan(null);
      const text = withComposeNotice(
        result.compose ||
          "# 该应用未提供 compose 模板，安装后可在此手工补充编排文件",
      );
      setGenerated(text);
      setCompose(text);
      setWarnings(result.warnings || []);
      setPortConflicts(result.port_conflicts || []);
      setMounts(result.mounts || []);
      setSyncs(result.syncs || []);
      setPlanDatabases(result.databases ?? []);
      setEnvFile(result.env_file || "");
      setEnvExample(result.example_file || "");
      setEnvContent(result.env_content || "");
      setVars(result.vars || {});
      setEditing(false);
      return true;
    },
    [
      detail,
      channel,
      customKeys,
      normalizeExtraEnv,
      collectMounts,
      setPlanDatabases,
      network,
    ],
  );

  /** 新开安装向导时重置全部计划相关状态 */
  const resetPlan = useCallback(() => {
    planSeq.current++;
    setCompose("");
    setGenerated("");
    setBinaryPlan(null);
    setPackagePlan(null);
    setEditing(false);
    setWarnings([]);
    setPortConflicts([]);
    setMounts([]);
    setSyncs([]);
    setEnvFile("");
    setEnvExample("");
    setEnvContent("");
    setVars({});
  }, []);

  return {
    compose,
    setCompose,
    generated,
    setGenerated,
    binaryPlan,
    packagePlan,
    editing,
    setEditing,
    warnings,
    setWarnings,
    portConflicts,
    setPortConflicts,
    mounts,
    setMounts,
    syncs,
    setSyncs,
    envFile,
    setEnvFile,
    envExample,
    setEnvExample,
    envContent,
    setEnvContent,
    vars,
    refreshCompose,
    resetPlan,
  };
}
