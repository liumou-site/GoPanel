/** 安装向导右上角的操作按钮区（从 InstallDrawer 拆出以满足行数门禁）。 */
import { Button, Space } from "antd";
import { STEP_NETWORK, STEP_PARAMS, STEP_PROGRESS } from "@/hooks/installSteps";

interface Props {
  step: number;
  planning: boolean;
  executing: boolean;
  /** 本次安装的部署类型是否为非容器形态（binary / package：无网络选择步骤） */
  nonContainer: boolean;
  engineBlocked: boolean;
  permissionsBlocked: boolean;
  portConflictBlocked: boolean;
  /** 网络列表加载中：禁用下一步，避免提交尚未校验的网络 */
  networkLoading: boolean;
  onPreview: () => void;
  onBack: () => void;
  onApply: () => void;
  onNextStep: () => void;
}

export default function InstallDrawerActions({
  step,
  planning,
  executing,
  nonContainer,
  engineBlocked,
  permissionsBlocked,
  portConflictBlocked,
  networkLoading,
  onPreview,
  onBack,
  onApply,
  onNextStep,
}: Props) {
  if (step === STEP_PROGRESS) {
    return null;
  }
  if (step === STEP_PARAMS) {
    return (
      <Button
        loading={planning}
        disabled={permissionsBlocked || engineBlocked}
        title={
          engineBlocked
            ? "当前容器引擎不兼容 Docker 应用，请先切换引擎"
            : permissionsBlocked
              ? "需先阅读并勾选确认下方特殊权限"
              : undefined
        }
        onClick={onPreview}
      >
        {nonContainer ? "预览安装并下一步" : "预览参数并下一步"}
      </Button>
    );
  }
  if (step === STEP_NETWORK) {
    return (
      <Space>
        <Button onClick={onBack}>上一步</Button>
        <Button
          type="primary"
          loading={planning}
          disabled={engineBlocked || networkLoading}
          title={
            engineBlocked
              ? "当前容器引擎不兼容 Docker 应用，请先切换引擎"
              : networkLoading
                ? "正在读取当前引擎网络，请稍候"
                : undefined
          }
          onClick={onNextStep}
        >
          下一步
        </Button>
      </Space>
    );
  }
  return (
    <Space>
      <Button onClick={onBack}>上一步</Button>
      <Button
        type="primary"
        loading={executing}
        disabled={permissionsBlocked || portConflictBlocked || engineBlocked}
        title={
          engineBlocked
            ? "当前容器引擎不兼容 Docker 应用，请先切换引擎"
            : portConflictBlocked
              ? "检测到端口占用冲突，请返回第一步修改宿主机端口或停止占用服务"
              : permissionsBlocked
                ? "需先阅读并勾选确认下方特殊权限"
                : undefined
        }
        onClick={onApply}
      >
        开始安装
      </Button>
    </Space>
  );
}
