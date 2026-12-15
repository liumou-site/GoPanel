/** 更新方式 */
export type UpgradeMethod = "binary" | "manual";

/** 更新通道：stable 只检测正式发布版本 / dev 包含预发布版本 */
export type UpgradeChannel = "stable" | "dev";

/** 一次更新检查的结果 */
export interface UpgradeInfo {
  /** 下行数据：当前版本号 */
  current_version: string;
  /** 下行数据：最新版本号 */
  latest_version: string;
  /** 下行数据：是否有可用更新 */
  has_update: boolean;
  /** 该版本是否被用户忽略 */
  ignored: boolean;
  /** 是否预发布版本（tag 含 - 后缀） */
  prerelease: boolean;
  /** 下行数据：发布说明 */
  release_notes: string;
  /** 下行数据：发布页地址 */
  release_url: string;
  /** 可下载的附件地址（空表示需手动下载） */
  download_url: string;
  /** 下行数据：下载附件名 */
  asset_name: string;
  /** 下行数据：包名 */
  package: string;
  /** 下行数据：推荐更新方式 */
  method: UpgradeMethod;
  /** 下行数据：目标安装路径 */
  target_path: string;
  /** 下行数据：说明文案 */
  message: string;
  /** 下行数据：检查时间（Unix 秒） */
  checked_at: number;
  /** 版本数据来源：cnb_api（CNB 平台 Releases 接口） */
  source: string;
  /** 本次检测使用的更新通道：stable（稳定版）/ dev（开发版） */
  channel: UpgradeChannel | string;
  /** 更新通道中文标签 */
  channel_label: string;
  /** 当前版本构建日期（Unix 秒，0 表示未知）；开发通道按发布上传时间比较时展示 */
  current_build_at: number;
  /** 发布方最后一次上传升级包时间（Unix 秒，0 表示未知）；开发通道按发布上传时间比较时展示 */
  latest_built_at: number;
  /** 开发通道的时间判据来源：asset（附件上传时间）/ release（Release 时间） */
  time_source: string;
  /** 最新版本的发布标签原文（含 v 前缀，如 v5.5.0；开发通道固定为 dev） */
  latest_tag: string;
  /** 该发布标签的发布时间（Unix 秒，0 表示未知） */
  latest_published_at: number;
}

/** 升级预览中「新旧版本对比」的一侧 */
export interface UpgradeVersionSide {
  /** 版本号（不含 v 前缀） */
  version: string;
  /** 发布标签（含 v 前缀）；当前侧为空表示本地构建没有对应发布标签 */
  tag: string;
  /** 版本类型：stable / dev */
  channel: string;
  /** 版本类型中文标签 */
  channel_label: string;
  /** 是否预发布 */
  prerelease: boolean;
  /** 构建提交哈希（未注入为空） */
  commit: string;
  /** 构建时间（Unix 秒，0 表示未知） */
  build_at: number;
  /** 该发布标签的发布时间（Unix 秒，0 表示未知） */
  published_at: number;
  /** 程序路径（目标侧为空：新版本尚未落盘） */
  path: string;
  /** 裸二进制体积（字节，0 表示未知） */
  binary_size: number;
  /** 升级包（.tar.gz）体积（字节，0 表示未知） */
  package_size: number;
}

/** 升级落盘目录所在分区的空间情况 */
export interface UpgradeDiskSpace {
  /** 落盘目录（程序所在目录） */
  dir: string;
  /** 当前剩余空间（字节，0 表示取不到） */
  free: number;
  /** 本次升级至少需要（升级包体积 + 预留量；0 表示体积未知无法估算） */
  required: number;
  /** 是否满足 */
  enough: boolean;
}

/** 升级预览（GET /upgrade/preview） */
export interface UpgradePreview {
  /** 检查结果（与 /upgrade/check 同构） */
  info: UpgradeInfo;
  /** 当前运行版本 */
  current: UpgradeVersionSide;
  /** 目标版本 */
  target: UpgradeVersionSide;
  /** 落盘分区空间 */
  disk: UpgradeDiskSpace;
  /** 是否可走在线升级（有新版本 + 二进制部署 + 有可用附件地址） */
  can_upgrade: boolean;
}

/** 更新通道查询/切换结果 */
export interface UpgradeChannelResult {
  /** 通道标识：stable（稳定版）/ dev（开发版） */
  channel: UpgradeChannel | string;
  /** 通道中文标签 */
  label: string;
}

/** 升级进度状态 */
export type UpgradeStatus =
  "idle" | "downloading" | "downloaded" | "replacing" | "done" | "error";

/** 升级进度 */
export interface UpgradeProgress {
  /** 下行数据：当前状态 */
  status: UpgradeStatus;
  /** 下行数据：进度说明 */
  message: string;
  /** 下行数据：进度百分比 0-100 */
  percent: number;
  /** 下行数据：当前步 */
  current: number;
  /** 下行数据：总步数 */
  total: number;
  /** 下行数据：是否正在进行 */
  active: boolean;
  /** 下行数据：更新时间（Unix 秒） */
  updated_at: number;
}

/** 进度查询结果 */
export interface UpgradeProgressResult {
  /** 下行数据：升级进度 */
  progress: UpgradeProgress;
  /** 是否已有下载完成、等待重启生效的升级包 */
  has_pending: boolean;
  /** 下行数据：待生效升级包路径 */
  pending_path: string;
}

/** 关于信息 */
export interface AboutInfo {
  /** 下行数据：产品名 */
  name: string;
  /** 下行数据：版本号（开发版为 gvt 版本集合的实际版本；正式版为发布标签） */
  version: string;
  /** 下行数据：版本类型标识（dev=开发版 / stable=正式版） */
  channel: string;
  /** 下行数据：版本类型中文标签（开发版 / 稳定版） */
  channel_label: string;
  /** 下行数据：构建提交哈希（未注入为空） */
  commit: string;
  /** 下行数据：构建日期（未注入为空） */
  build_date: string;
  /** 下行数据：包名 */
  package: string;
  /** 下行数据：Go 版本 */
  go_version: string;
  /** 下行数据：操作系统 */
  os: string;
  /** 下行数据：架构 */
  arch: string;
  /** 下行数据：作者 */
  author: string;
  /** 下行数据：源码仓库地址 */
  repo_url: string;
  /** 下行数据：发布页地址 */
  release_url: string;
  /** 下行数据：升级方式 */
  upgrade_method: UpgradeMethod;
  /** 下行数据：安装路径 */
  target_path: string;
  /** 下行数据：是否可重启 */
  restartable: boolean;
}

/** 回滚可用性状态 */
export interface RollbackStatus {
  /** 当前环境是否支持回滚（Linux 二进制形态） */
  available: boolean;
  /** 是否存在可回滚的备份 */
  has_backup: boolean;
  /** 备份文件路径 */
  backup_path: string;
  /** 备份大小（字节） */
  backup_size: number;
  /** 备份时间（Unix 秒） */
  backup_mod_time: number;
}

/** 闲时自动更新设置（GET/POST /upgrade/auto） */
export interface UpgradeAutoSettings {
  /** 是否启用：检测窗口内发现新版本时自动下载升级包并替换重启 */
  enabled: boolean;
  /** 检测窗口起点（HH:MM，本地时区） */
  window_start: string;
  /** 检测窗口终点（HH:MM，本地时区；早于起点表示跨午夜窗口） */
  window_end: string;
  /** 最近一次修改时间（Unix 秒） */
  updated_at: number;
}

/** 升级记录动作 */
export type UpgradeRecordAction =
  "download" | "apply" | "rollback" | "watch_rollback";

/** 升级记录来源 */
export type UpgradeRecordSource =
  "manual" | "auto" | "cli" | "node" | "watchdog";

/** 一条升级记录 */
export interface UpgradeRecord {
  /** 自增主键 */
  id: number;
  /** 发生时间（Unix 秒） */
  created: number;
  /** 触发时的更新通道（stable / dev） */
  channel: string;
  /** 动作：download 下载升级包 / apply 应用升级 / rollback 回滚 / watch_rollback 看门狗自动回滚 */
  action: UpgradeRecordAction | string;
  /** 来源：manual 手动 / auto 闲时自动 / cli 命令行 / node 子节点 / watchdog 看门狗 */
  source: UpgradeRecordSource | string;
  /** 触发时的运行版本（未知为空） */
  from_version: string;
  /** 目标版本（上传与回滚可能未知为空） */
  to_version: string;
  /** 是否成功 */
  success: boolean;
  /** 结果说明 */
  message: string;
}

/** 升级记录分页结果（GET /upgrade/records） */
export interface UpgradeRecordListResult {
  /** 当前页记录 */
  list: UpgradeRecord[];
  /** 符合条件的总记录数 */
  total: number;
  /** 当前页码 */
  page: number;
  /** 每页条数 */
  size: number;
}
