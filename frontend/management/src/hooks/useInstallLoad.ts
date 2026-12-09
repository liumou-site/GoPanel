/** 安装向导的详情加载：打开抽屉时拉取应用详情并回填、重置各步状态 */
import { useEffect, useRef } from "react";
import type { FormInstance } from "antd";
import { message } from "antd";
import { getStoreAppDetail } from "@/api/store";
import type { StoreAppItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import { buildInitialValues } from "@/views/Store/DynamicOptionForm";
import { STEP_PARAMS } from "./installSteps";

/** 打开抽屉时把应用声明回填进表单，并把上一次安装的残留状态清干净 */
export function useInstallLoad(opts: {
  app: StoreAppItem | null;
  open: boolean;
  form: FormInstance;
  setDetail: (d: StoreAppItem | null) => void;
  setInstallType: (t: string) => void;
  setChannel: (c: string) => void;
  setVersion: (v: string) => void;
  setStep: (s: number) => void;
  setTaskId: (id: string) => void;
  setPermissionsConfirmed: (v: boolean) => void;
  setNetwork: (n: string) => void;
  loadMountDefaults: (volumes?: StoreAppItem["volumes"]) => void;
  loadPortDefaults: (ports?: StoreAppItem["ports"]) => void;
  loadDatabaseFormDefaults: (
    ident: string,
    databases: NonNullable<StoreAppItem["databases"]>,
  ) => void;
  resetPlan: () => void;
  resetMounts: () => void;
  resetPorts: () => void;
  resetDatabases: () => void;
  lastPlanSignature: { current: string };
}) {
  const {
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
  } = opts;

  // 详情请求序号：快速切换应用时，旧请求晚到不得覆盖新应用详情。
  const requestSeq = useRef(0);

  useEffect(() => {
    const seq = ++requestSeq.current;
    if (!open || !app) {
      setDetail(null);
      return;
    }
    // 先清空上一个应用的详情，避免请求在途期间展示旧数据。
    setDetail(null);
    getStoreAppDetail(app.id)
      .then((data) => {
        if (seq !== requestSeq.current) {
          return;
        }
        // 响应必须仍属于当前应用，双保险防止 app.id 快速变化。
        if (data.id !== app.id) {
          return;
        }
        setDetail(data);
        // 多类型应用安装类型默认取主类型（types[0]，缺省回退 type 字段）
        setInstallType(
          data.types && data.types.length > 0 ? data.types[0] : data.type,
        );
        setChannel(data.channel || "");
        // 平台版本 tag 由 StoreRepoTags 拉取列表后回填默认值（拉取失败保持空串 =
        // 使用应用注册版本），先清掉上一次安装的残留选择
        setVersion("");
        form.resetFields();
        form.setFieldsValue(buildInitialValues(data.options || []));
        // 挂载配置：宿主机路径 / 容器路径 / 属主属组以应用声明回填，用户可修改或新增
        loadMountDefaults(data.volumes);
        // 端口与防火墙：以应用声明回填，防火墙默认放行；特殊权限确认每次重置
        loadPortDefaults(data.ports);
        setPermissionsConfirmed(false);
        // 网络选择每次重置为「引擎默认网络」
        setNetwork("");
        // 应用声明了数据库需求：按组填充关联表单默认值并拉取可选实例
        if (data.databases && data.databases.length > 0) {
          loadDatabaseFormDefaults(data.ident, data.databases);
        }
      })
      .catch((err) => {
        if (seq !== requestSeq.current) return;
        message.error(reportError(err, "读取应用详情失败"));
      });
    setStep(STEP_PARAMS);
    setTaskId("");
    resetPlan();
    resetMounts();
    resetPorts();
    resetDatabases();
    lastPlanSignature.current = "";
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, app]);
}
