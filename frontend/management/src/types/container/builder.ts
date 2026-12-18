/** 容器构建器（Docker Buildx）类型 */

/** 构建器节点信息 */
export interface DockerBuilderNode {
  /** 节点名称 */
  name: string;
  /** 节点端点（如 unix:///var/run/docker.sock） */
  endpoint: string;
  /** 节点状态（running / inactive 等） */
  status: string;
  /** BuildKit 版本 */
  buildkit_version?: string;
  /** 支持的构建平台 */
  platforms?: string[];
  /** 节点标签 */
  labels?: Record<string, string>;
  /** BuildKit 启动参数 */
  flags?: string[];
  /** 驱动选项 */
  driver_opts?: Record<string, string>;
}

/** 构建器实例信息 */
export interface DockerBuilder {
  /** 构建器名称 */
  name: string;
  /** 驱动类型（docker / docker-container / kubernetes / remote） */
  driver: string;
  /** 是否为当前选中的构建器 */
  current: boolean;
  /** 是否为动态构建器 */
  dynamic: boolean;
  /** 汇总状态（running / inactive / unknown 等） */
  status: string;
  /** 节点数量 */
  node_count: number;
  /** 最近活动时间（RFC3339，零值表示无活动） */
  last_activity?: string;
  /** BuildKit 缓存总大小（字节，无数据时省略） */
  cache_bytes?: number;
  /** 节点列表 */
  nodes: DockerBuilderNode[];
}

/** 创建构建器入参 */
export interface DockerBuilderCreateInput {
  /** 构建器名称 */
  name: string;
  /** 驱动类型：docker-container / kubernetes / remote */
  driver?: string;
  /** 目标端点或 Docker Context，留空使用当前上下文 */
  endpoint?: string;
  /** 节点名称（可选） */
  node?: string;
  /** 构建平台列表（如 linux/amd64） */
  platforms?: string[];
  /** 驱动选项（KEY=VALUE） */
  driver_opts?: string[];
  /** BuildKit 启动参数 */
  buildkitd_flags?: string;
  /** 镜像加速地址列表（用于加速 Docker Hub 拉取） */
  registry_mirrors?: string[];
  /** 创建后设为当前构建器 */
  use?: boolean;
  /** 创建后立即启动构建器 */
  bootstrap?: boolean;
}

/** 构建器创建结果 */
export interface DockerBuilderCreateResult {
  /** 创建成功的构建器名称 */
  name: string;
}

/** 构建器缓存清理结果 */
export interface DockerBuilderPruneResult {
  /** buildx prune 原始输出 */
  output: string;
}
