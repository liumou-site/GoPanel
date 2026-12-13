/** LXC 容器 CPU / 内存规格（GET /manager/container/lxc_container_resource） */
export interface LXCResourceInfo {
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：绑定的逻辑核数量，0 表示不限 */
  cpu_cores: number;
  /** 下行数据：内存上限（字节），0 表示不限 */
  memory_limit_bytes: number;
  /** 下行数据：swap 上限（字节），0 表示不限 */
  swap_limit_bytes: number;
  /** 下行数据：当前内存占用（字节） */
  memory_usage_bytes: number;
  /** 下行数据：当前内存使用率（%，未设上限时为 0） */
  memory_usage_percent: number;
  /** 下行数据：当前 CPU 使用率（%，首次采样为 0） */
  cpu_usage_percent: number;
  /** 下行数据：宿主机逻辑核数 */
  host_cpus: number;
  /** 下行数据：宿主机总内存（字节） */
  host_memory_bytes: number;
  /** 下行数据：cgroup 版本（1/2） */
  cgroup_version: number;
  /** 下行数据：容器是否运行中 */
  running: boolean;
}

/** 调整 LXC 容器 CPU / 内存规格的请求体 */
export interface LXCResourceUpdate {
  /** 容器名 */
  name: string;
  /** 绑定的逻辑核数量，0 表示不限 */
  cpu_cores: number;
  /** 内存上限（字节），0 表示不限 */
  memory_limit_bytes: number;
  /** swap 上限（字节），0 表示不限 */
  swap_limit_bytes: number;
}
