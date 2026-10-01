/**
 * 应用商店「版本类型（渠道）」与「支持架构」的展示口径。
 *
 * 渠道取值固定三档（与 gopanel.store/v1 规范一致）：
 * stable 稳定版 / beta 测试版 / dev 开发版。
 */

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

/** 架构展示名（在 GOARCH 取值后补充别名，便于识别） */
const ARCH_ALIASES: Record<string, string> = {
  amd64: "x86_64",
  arm64: "aarch64",
  arm: "arm 32 位",
  "386": "x86 32 位",
};

/** 架构展示名（未知取值回退为原值） */
export function storeArchLabel(arch: string): string {
  const alias = ARCH_ALIASES[arch];
  return alias ? `${arch}（${alias}）` : arch;
}
