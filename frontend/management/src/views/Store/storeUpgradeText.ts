/**
 * 更新判定展示文案：Docker 应用按镜像摘要更新，没有目标 tag；
 * 二进制应用仍按版本 tag 展示。统一收口，避免卡片 / 详情 / 弹窗各写一套。
 */
export type UpgradeTargetLike = {
  update_mode?: string;
  image_ref?: string;
  target_tag?: string;
  current_image_digest?: string;
  target_image_digest?: string;
};

/** 是否为 Docker 镜像更新（没有目标 tag，只有镜像引用与摘要） */
export function isImageUpgrade(item?: UpgradeTargetLike | null): boolean {
  if (!item) return false;
  return item.update_mode === "image" || (!item.target_tag && !!item.image_ref);
}

/** 卡片 / 标签上的可升级文案：镜像更新不显示 tag */
export function upgradeBadgeText(item?: UpgradeTargetLike): string {
  if (isImageUpgrade(item)) return "镜像有更新";
  return item?.target_tag ? `可升级 ${item.target_tag}` : "可升级";
}

/** 镜像摘要缩写：sha256:abcd… 只留前 12 位，便于在提示里对比 */
export function shortDigest(digest?: string): string {
  const raw = (digest || "").trim();
  if (!raw) return "";
  const value = raw.includes(":") ? raw.slice(raw.indexOf(":") + 1) : raw;
  return value.length > 12 ? `${value.slice(0, 12)}…` : value;
}
