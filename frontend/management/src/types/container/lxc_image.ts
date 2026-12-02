/** 容器管理 — LXC 专属镜像与创建参数类型 */

/** 国内高校 / 教育网预置 LXC 镜像站 */
export interface LXCMirrorPreset {
  label: string;
  url: string;
  note: string;
}

/** LXC 镜像源设置 */
export interface LXCMirrorSettings {
  mirror: string;
  default: string;
  presets: LXCMirrorPreset[];
  updated_at: number;
}

/** 镜像站连通性检测结果 */
export interface LXCMirrorCheckResult {
  reachable: boolean;
  mirror: string;
  latency_ms: number;
  images: number;
  message?: string;
}

/** 一个 LXC 镜像（download 缓存或本地 rootfs 归档） */
export interface LXCImageEntry {
  id: string;
  name: string;
  dist: string;
  release: string;
  arch: string;
  variant: string;
  /** remote=download 模板缓存；local=本地上传 rootfs */
  source: "remote" | "local";
  build?: string;
  server?: string;
  size: number;
  created: number;
}

/** 拉取 LXC 镜像参数 */
export interface LXCPullImageOptions {
  dist: string;
  release: string;
  arch: string;
  variant?: string;
  mirror?: string;
}

/** 从镜像创建 LXC 容器参数 */
export interface LXCCreateContainerOptions {
  name: string;
  image_id: string;
  start: boolean;
  mirror?: string;
}

/** 从镜像创建 LXC 容器结果 */
export interface LXCCreateContainerResult {
  name: string;
  image_id: string;
  started: boolean;
  start_error?: string;
}
