/**
 * 应用商店「版本类型（渠道）」与「支持架构」的展示口径。
 *
 * 渠道取值固定三档（与 gopanel.store/v1 规范一致）：
 * stable 稳定版 / beta 测试版 / dev 开发版。
 */
import type { StoreChannel } from "@/types/store/options";

/** 选中渠道：空值回退缺省渠道（与后端 ResolveStoreChannel 口径一致） */
export function resolveStoreChannel(
  list: StoreChannel[],
  name: string,
): StoreChannel | undefined {
  return (
    list.find((item) => item.name === name) ||
    list.find((item) => item.default) ||
    list[0]
  );
}

/**
 * 渠道的滚动标签：非空表示镜像 tag 固定跟随该标签（开发版 dev 等），
 * 此时「安装版本」下拉不再参与镜像渲染。
 */
export function storeChannelRollingTag(
  list: StoreChannel[],
  name: string,
): string {
  return (resolveStoreChannel(list, name)?.tag || "").trim();
}

export interface StoreChannelOption {
  value: string; /** 渠道标识值（stable/beta/dev） */
  label: string; /** 渠道显示名称 */
  color: string; /** 渠道标签颜色（antd 预设色） */
}

/** 渠道候选（应用市场筛选用） */
export const STORE_CHANNELS: StoreChannelOption[] = [
  { value: "stable", label: "稳定版", color: "green" },
  { value: "beta", label: "测试版", color: "orange" },
  { value: "dev", label: "开发版", color: "purple" },
];

/** 全部渠道哨兵值（antd Select 不支持空字符串选项） */
export const ALL_CHANNEL = "__all__";

/** 渠道展示名（未知取值回退为渠道名本身） */
export function storeChannelLabel(channel: string): string {
  return (
    STORE_CHANNELS.find((item) => item.value === channel)?.label || channel
  );
}

/** 渠道标签颜色 */
export function storeChannelColor(channel: string): string {
  return (
    STORE_CHANNELS.find((item) => item.value === channel)?.color || "default"
  );
}

/**
 * 版本号展示文案：按平台 tag 安装时版本可能已带 `v` 前缀（如 v1.9.1），
 * 统一在这里补齐 / 去重，避免已安装列表出现 `vv1.9.1`。
 */
export function storeVersionText(version: string): string {
  const value = (version || "").trim();
  if (!value) return "";
  return /^v/i.test(value) ? value : `v${value}`;
}

/** 支持架构的展示口径（应用卡片与安装向导共用） */

/** 推导支持架构所需的最小字段（应用详情、卡片、已安装项通用） */
export interface StoreArchSource {
  /** 逗号分隔的架构（多个仓库口径不一时作为回退来源） */
  arch?: string;
  /** 后端归一后的架构列表（amd64 / arm64 …，空表示不限） */
  arch_list?: string[];
}

/**
 * 支持架构列表：优先取后端归一后的 arch_list，缺省时回退解析逗号分隔的 arch。
 * 后端已把 x86_64 / aarch64 / armv7 等别名归一为 GOARCH 取值并去重。
 */
export function storeArchList(app: StoreArchSource): string[] {
  const raw = app.arch_list?.length
    ? app.arch_list
    : (app.arch || "").split(",");
  return [...new Set(raw.map((item) => item.trim()).filter(Boolean))];
}

/**
 * 支持架构展示文案：直接用 GOARCH 取值（amd64 / arm64 …）以「、」连接。
 * 不再追加 x86_64 / aarch64 等别名——同一架构两种写法徒增阅读负担，
 * 且后端已统一归一为 GOARCH。未声明架构时返回「不限」。
 */
export function storeArchText(app: StoreArchSource): string {
  const list = storeArchList(app);
  return list.length > 0 ? list.join("、") : "不限";
}
