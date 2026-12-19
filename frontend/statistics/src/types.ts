/** 统计接口的响应类型（与后端 internal/model/statistics/responses.go 一一对应） */

/** 统计概览 */
export interface Overview {
  /** 安装次数（安装事件总数） */
  total_installs: number;
  /** 去重后的实例数 */
  total_instances: number;
  /** 升级次数 */
  total_upgrades: number;
  /** 升级失败次数 */
  upgrade_failed: number;
  /** 最近 30 天有上报的实例数 */
  active_instances: number;
  /** 应用安装次数总和 */
  total_apps: number;
  /** 统计生成时间（Unix 秒） */
  updated_at: number;
}

/** 版本号分布条目 */
export interface VersionRank {
  version: string;
  channel: string;
  instances: number;
}

/** 架构分布条目 */
export interface ArchRank {
  arch: string;
  instances: number;
}

/** 应用安装次数排行条目 */
export interface AppRank {
  ident: string;
  name: string;
  repo_key: string;
  installs: number;
  latest_version: string;
}

/** 新增安装趋势点 */
export interface TrendPoint {
  date: string;
  installs: number;
}

/** 仓库收藏 / Fork 趋势点（累计值） */
export interface RepoMetricPoint {
  date: string;
  stars: number;
  forks: number;
}

/** 单个平台仓库的收藏 / Fork 当前值与趋势 */
export interface RepoStats {
  /** 平台标识（cnb / github） */
  platform: string;
  /** 仓库标识（owner/repo） */
  repo: string;
  /** 仓库主页地址 */
  repo_url: string;
  /** 最新收藏（Star）数 */
  stars: number;
  /** 最新 Fork 数 */
  forks: number;
  /** 默认分支当前提交总数 */
  commits: number;
  /** 最近一次成功采集时间（Unix 秒，0=尚未采集） */
  updated_at: number;
  /** 最近 N 天趋势 */
  trend: RepoMetricPoint[];
}

/** 分页排行结果（与后端 RankPage[T] 对应） */
export interface PagedRank<T> {
  /** 当前页数据 */
  list: T[];
  /** 总条数（聚合后的组数） */
  total: number;
  /** 当前页码（从 1 开始） */
  page: number;
  /** 每页条数 */
  page_size: number;
}
