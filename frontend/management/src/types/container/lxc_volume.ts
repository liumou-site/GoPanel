/** 容器管理 — LXC 附加磁盘类型。 */

/** LXC 附加磁盘（目录卷） */
export interface LXCAttachedDisk {
  name: string;
  /** 宿主机目录 */
  path: string;
  /** 容器内挂载路径；未挂载为空 */
  target: string;
  attached: boolean;
  used_bytes: number;
  created_unix: number;
}

/** 磁盘变更结果 */
export interface LXCDiskActionResult {
  name: string;
  disk: LXCAttachedDisk;
  /** 是否因配置变更重启过容器 */
  restarted: boolean;
}
