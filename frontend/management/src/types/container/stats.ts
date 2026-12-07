/** 容器资源使用率（百分比 + 悬浮详情原始计数） */
export interface DockerContainerStat {
  /** 下行数据：容器ID */
  id: string;
  /** 下行数据：CPU 使用率（%） */
  cpu: number;
  /** 下行数据：内存使用率（%） */
  mem: number;
  /** 下行数据：容器累计 CPU 时间（纳秒） */
  cpu_total_usage: number;
  /** 下行数据：系统累计 CPU 时间（纳秒） */
  system_cpu: number;
  /** 下行数据：在线核心数 */
  cores: number;
  /** 下行数据：内存使用（字节） */
  mem_usage: number;
  /** 下行数据：缓存使用（字节） */
  mem_cache: number;
  /** 下行数据：内存限额（字节） */
  mem_limit: number;
  /** 下行数据：累计接收字节 */
  net_rx_bytes: number;
  /** 下行数据：累计发送字节 */
  net_tx_bytes: number;
  /** 下行数据：接收速率（字节/秒，首次采样为 0） */
  net_rx_rate: number;
  /** 下行数据：发送速率（字节/秒，首次采样为 0） */
  net_tx_rate: number;
}

/** 容器磁盘占用（按需查询） */
export interface DockerContainerSize {
  /** 下行数据：容器ID */
  id: string;
  /** 下行数据：可写层大小（字节） */
  size_rw: number;
  /** 下行数据：含只读镜像层的总大小（字节） */
  size_rootfs: number;
}
