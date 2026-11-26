/**
 * Docker 配置项的版本适用性查询。
 *
 * 把「从 daemon_status 的 items 里按 key 找一项、读出它的版本结论」收成一处：
 * 每个字段各写一遍 `status?.items?.find(...)` 会散出十几份同样的逻辑，
 * 改一次判定口径要翻整页。
 *
 * 版本未知时后端一律给 applicable=true —— 前端因此不需要再判一次「有没有版本」，
 * 跟着后端走即可，避免两边各有一套「什么时候该禁用」的规则。
 */
import type {
  DockerDaemonItemStatus,
  DockerDaemonStatus,
} from "@/types/container/response";

/** 单个配置项的版本结论（缺项时视为「可用」，不误禁） */
export interface ItemVersionState {
  /** 当前版本是否可用 */
  applicable: boolean;
  /** 当前版本是否已废弃 */
  deprecated: boolean;
  /** 版本相关说明（版本边界 / 不适用的原因） */
  note?: string;
  /** 引入该项所需的最低版本 */
  minVersion?: string;
}

/** 取指定配置项的版本结论 */
export function itemVersionOf(
  status: DockerDaemonStatus | null | undefined,
  key: string,
): ItemVersionState {
  const item: DockerDaemonItemStatus | undefined = status?.items?.find(
    (it) => it.key === key,
  );
  return {
    applicable: item?.applicable !== false,
    deprecated: item?.deprecated === true,
    note: item?.note,
    minVersion: item?.min_version,
  };
}

/** 引擎版本是否低于面板最低支持版本（版本未知时视为达标，不误报） */
export function versionTooLow(
  status: DockerDaemonStatus | null | undefined,
): boolean {
  return status?.version_supported === false;
}
