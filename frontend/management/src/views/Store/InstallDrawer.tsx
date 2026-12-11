/**
 * 应用安装向导（Docker 应用四步；binary / package 无网络选择步骤）：
 *  第 1 步 安装参数：按 app.toml 的 options 渲染表单，点「预览参数」生成计划
 *  第 2 步 选择网络：默认引擎默认网络；其余选项实时读取当前引擎实际网络
 *  第 3 步 编排文件：展示按第一步参数生成的 compose，支持编辑模式手工修改
 * 各步之间可「上一步 / 下一步」往返；内容均保持挂载（仅切换可见性），
 * 返回上一步时已填参数、渠道、自定义变量与编排内容全部保留。
 *
 * 第三步是**后台任务的进度窗口**：安装请求创建任务后立即返回，进度、步骤、
 * 日志都来自任务行 —— 关掉抽屉也不影响安装，随时能在「任务中心」接着看，
 * 大镜像不会再因为前端等待超时而安装失败。
 *
 * 状态与请求逻辑在 @/hooks/useInstallDrawer；本文件只做步骤编排与渲染。
 */
import { Alert, Drawer, Steps } from "antd";
import { useCallback, useState } from "react";
import type { StoreAppItem } from "@/types/store/response";
import { useInstallDrawer } from "@/hooks/useInstallDrawer";
import { STEP_COMPOSE, STEP_PROGRESS } from "@/hooks/installSteps";
import InstallDrawerActions from "./InstallDrawerActions";
import InstallStepContent from "./InstallStepContent";
import InstallEngineBar from "./InstallEngineBar";

export default function InstallDrawer({
  app,
  open,
  onClose,
  onInstalled,
}: {
  app: StoreAppItem | null;
  open: boolean;
  onClose: () => void;
  onInstalled: () => void;
}) {
  const drawer = useInstallDrawer(app, open, onInstalled);
  const {
    detail,
    installType,
    step,
    permissionsConfirmed,
    portConflicts,
    planning,
    executing,
    handlePreview,
    handleNetworkNext,
    handleBackStep,
    handleApply,
  } = drawer;
  /** 本次安装的部署类型：多类型应用按向导所选，单类型取应用主类型 */
  const installTypeResolved = installType || detail?.type || "docker";
  /** 非容器形态：二进制与原生包都无编排文件，第二步展示对应部署计划 */
  const binary = installTypeResolved === "binary";
  const isPackage = installTypeResolved === "package";
  const nonContainer = binary || isPackage;
  /** Docker 应用必须有兼容容器引擎；子组件确认前先按不可用处理，防止抢跑预览 */
  const [engineBlocked, setEngineBlocked] = useState(true);
  /** 当前安装引擎端点标识：切换引擎后让「选择网络」步骤重新拉取实际网络 */
  const [networkEngineKey, setNetworkEngineKey] = useState("");
  /** 网络列表加载中：禁止点「下一步」，避免提交尚未校验的网络 */
  const [networkLoading, setNetworkLoading] = useState(false);
  const handleEngineChange = useCallback((key: string) => {
    setNetworkEngineKey(key);
  }, []);
  /** 应用声明了特殊权限但尚未确认：预览 / 安装按钮禁用（后端同样强制校验）；
   * 二进制由宿主机进程直接运行，[permissions] 的容器能力 / 挂载语义不适用。 */
  const permissionsBlocked =
    !nonContainer && !!detail?.permissions && !permissionsConfirmed;
  /** 安装计划检测到端口冲突：第 2 步禁止开始安装，需返回修改宿主机端口 */
  const portConflictBlocked = portConflicts.length > 0;
  /** 多类型应用：第一步展示部署类型选择（Docker 容器 / 二进制 + systemd） */
  const multiType = !!detail && (detail.types?.length ?? 0) > 1;

  return (
    <Drawer
      title={detail ? `安装 ${detail.name}` : "安装应用"}
      size={720}
      open={open}
      onClose={onClose}
      destroyOnHidden
      // 安装进行中时点遮罩不关闭：避免误触丢掉进度视图（任务本身不受影响，
      // 仍可在任务中心查看）；关闭按钮始终可用
      mask={{ closable: step !== STEP_PROGRESS }}
      extra={
        <InstallDrawerActions
          step={step}
          planning={planning}
          executing={executing}
          nonContainer={nonContainer}
          engineBlocked={engineBlocked}
          permissionsBlocked={permissionsBlocked}
          portConflictBlocked={portConflictBlocked}
          networkLoading={networkLoading}
          onPreview={handlePreview}
          onBack={handleBackStep}
          onApply={handleApply}
          onNextStep={handleNetworkNext}
        />
      }
    >
      {detail ? (
        <>
          <InstallEngineBar
            active={!nonContainer}
            onBlockedChange={setEngineBlocked}
            onEngineChange={handleEngineChange}
          />
          {portConflictBlocked && step === STEP_COMPOSE ? (
            <Alert
              type="error"
              showIcon
              style={{ marginBottom: 16 }}
              title="检测到宿主机端口占用冲突，安装已暂停"
              description={
                <span>
                  {portConflicts.join("；")}
                  。请返回第一步修改宿主机端口，或停止占用该端口的服务后重新预览；后端任务中的端口检查仍作为最后一道防线。
                </span>
              }
            />
          ) : null}
          <Steps
            size="small"
            current={step}
            style={{ marginBottom: 16 }}
            items={
              nonContainer
                ? [
                    { title: "配置参数", description: "填写并预览安装" },
                    {
                      title: "确认部署",
                      description: isPackage
                        ? "下载 + 包管理器安装"
                        : "下载 + systemd 注册",
                    },
                    { title: "安装进度", description: "后台执行，实时日志" },
                  ]
                : [
                    { title: "配置参数", description: "填写安装参数" },
                    { title: "选择网络", description: "默认 / 自定义" },
                    { title: "确认编排", description: "可编辑 yml 后安装" },
                    { title: "安装进度", description: "后台执行，实时日志" },
                  ]
            }
          />
          <InstallStepContent
            state={drawer}
            step={step}
            nonContainer={nonContainer}
            multiType={multiType}
            networkEngineKey={networkEngineKey}
            onNetworkLoadingChange={setNetworkLoading}
          />
        </>
      ) : null}
    </Drawer>
  );
}
