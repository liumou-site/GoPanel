/**
 * 安装向导步骤条摘要：已经过的步骤用实际选择值替换静态引导说明，
 * 让安装进度等后续步骤仍能看到前面选了什么（部署类型 / 渠道 / 版本 / 网络 / 编排）。
 */
import type { StoreChannel } from "@/types/store/options";
import type { StoreAppItem } from "@/types/store/response";
import {
  STEP_COMPOSE,
  STEP_NETWORK,
  STEP_PARAMS,
  installTypeLabel,
} from "@/hooks/installSteps";
import { resolveStoreChannel, storeChannelLabel } from "@/utils/storeChannel";
import { isComposeUntouched } from "./installCompose";

/** 构造步骤条摘要所需的已选状态 */
export interface InstallStepSummaryInput {
  detail: StoreAppItem;
  /** 当前显示的步骤索引（非容器已换算为 3 步索引） */
  displayStep: number;
  nonContainer: boolean;
  isPackage: boolean;
  multiType: boolean;
  installType: string;
  channel: string;
  channelList: StoreChannel[];
  version: string;
  network: string;
  compose: string;
  generated: string;
}

export interface InstallStepItem {
  title: string;
  description: string;
}

/** 第 1 步摘要：部署类型 / 版本类型 / 安装版本 */
function paramsSummary(state: InstallStepSummaryInput): string {
  const parts: string[] = [];
  if (state.multiType) {
    parts.push(installTypeLabel(state.installType || state.detail.type));
  }
  let rolling = false;
  if (!state.nonContainer) {
    const channelName = state.channel || state.detail.channel;
    const channel = resolveStoreChannel(state.channelList, channelName);
    const label =
      channel?.label || (channelName ? storeChannelLabel(channelName) : "");
    if (label) parts.push(label);
    // 滚动标签渠道（dev）的镜像 tag 固定跟随渠道，不展示安装版本
    rolling = !!channel?.tag;
  }
  const version = (
    state.version ||
    state.detail.latest_version ||
    state.detail.version ||
    ""
  ).trim();
  if (!rolling && version) parts.push(version);
  return parts.length > 0 ? parts.join(" · ") : "已配置安装参数";
}

/** 第 2 步摘要：应用注册网络优先，否则为实际选择的容器网络（空 = 引擎默认网络） */
function networkSummary(state: InstallStepSummaryInput): string {
  const appNetworks = state.detail.custom_networks || [];
  if (appNetworks.length > 0) {
    const names = Array.from(
      new Set(appNetworks.map((item) => item.name.trim()).filter(Boolean)),
    );
    return `应用网络：${names.join("、") || "已声明"}`;
  }
  return `已选：${state.network || "引擎默认网络"}`;
}

/** 确认编排 / 确认部署摘要：自动生成还是用户手动改过编排 */
function composeSummary(state: InstallStepSummaryInput): string {
  if (state.nonContainer) {
    return `已确认：${installTypeLabel(state.installType || state.detail.type)}`;
  }
  return isComposeUntouched(state.compose, state.generated)
    ? "已确认：自动生成"
    : "已确认：手动修改";
}

/** 按当前步骤生成步骤条：已越过的步骤展示选择值，未越过的步骤保留引导文案 */
export function installStepItems(
  state: InstallStepSummaryInput,
): InstallStepItem[] {
  if (state.nonContainer) {
    return [
      {
        title: "配置参数",
        description:
          state.displayStep > 0 ? paramsSummary(state) : "填写并预览安装",
      },
      {
        title: "确认部署",
        description:
          state.displayStep > 1
            ? composeSummary(state)
            : state.isPackage
              ? "下载 + 包管理器安装"
              : "下载 + systemd 注册",
      },
      { title: "安装进度", description: "后台执行，实时日志" },
    ];
  }
  return [
    {
      title: "配置参数",
      description:
        state.displayStep > STEP_PARAMS ? paramsSummary(state) : "填写安装参数",
    },
    {
      title: "选择网络",
      description:
        state.displayStep > STEP_NETWORK
          ? networkSummary(state)
          : (state.detail.custom_networks?.length ?? 0) > 0
            ? "应用自定义网络"
            : "默认 / 自定义",
    },
    {
      title: "确认编排",
      description:
        state.displayStep > STEP_COMPOSE
          ? composeSummary(state)
          : "可编辑 yml 后安装",
    },
    { title: "安装进度", description: "后台执行，实时日志" },
  ];
}
