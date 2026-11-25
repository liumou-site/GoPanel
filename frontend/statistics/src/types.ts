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
