/** LXC 容器启动策略（GET /manager/container/lxc_container_startup） */
export interface LXCStartupInfo {
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：宿主机启动时是否自动拉起 */
  onboot: boolean;
  /** 下行数据：启动顺序，数字越小越先启动；0 表示未设置 */
  start_order: number;
  /** 下行数据：lxc.start.delay（秒），未配置为 0 */
  delay_seconds: number;
}

/** 调整 LXC 容器启动策略的请求体 */
export interface LXCStartupUpdate {
  /** 容器名 */
  name: string;
  /** 宿主机启动时是否自动拉起 */
  onboot: boolean;
  /** 启动顺序（1-100） */
  start_order: number;
}
