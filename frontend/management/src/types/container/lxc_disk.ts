/** 容器管理 — LXC 容器磁盘容量与扩容类型。 */

/** LXC 容器 rootfs 磁盘信息 */
export interface LXCDiskInfo {
  name: string;
  /** dir / loop / block / lvm / zfs / btrfs 等 */
  rootfs_type: string;
  rootfs_path: string;
  /** 目录型 rootfs 为 0，表示与宿主机共用文件系统 */
  capacity_bytes: number;
  used_bytes: number;
  available_bytes: number;
  host_free_bytes: number;
  can_resize: boolean;
  /** convert_loop / grow_loop / unsupported */
  resize_mode: string;
  reason?: string;
}

/** 扩容结果 */
export interface LXCDiskResizeResult {
  name: string;
  rootfs_type: string;
  rootfs_path: string;
  target_bytes: number;
  capacity_bytes: number;
  backup_path?: string;
  restarted: boolean;
}
