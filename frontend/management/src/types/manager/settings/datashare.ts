/** 系统设置 — 数据共享（安装统计上报）的类型定义 */

/** 数据共享状态（GET /manager/settings/datashare） */
export interface DataShareStatus {
  /** 是否参与数据共享 */
  share: boolean;
  /** 上报目标统计端地址 */
  remote_url: string;
  /** 本机安装 ID（统计端去重口径，与主机名 / IP 无关） */
  install_id: string;
  /** 数据共享是否在生效（关闭时不上报任何数据） */
  enabled: boolean;
  /** 最近一次上报成功时间（Unix 秒，0=尚未成功） */
  last_report_at: number;
  /** 最近一次上报失败原因（空表示无错误） */
  last_error: string;
  /** 应用商店是否已接上安装次数排序（统计端可达且已有数据） */
  rank_enabled: boolean;
}

/** 保存数据共享设置（POST /manager/settings/datashare） */
export interface SaveDataShareParams {
  /** 是否参与数据共享 */
  share: boolean;
  /** 上报目标统计端地址（留空回退官方地址） */
  remote_url: string;
}
