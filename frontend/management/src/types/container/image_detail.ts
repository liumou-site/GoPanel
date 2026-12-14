/** 镜像详情类型（从 detail.ts 拆出，保持 @/types/container/detail 再导出） */
export interface DockerImageDetail {
  /** 下行数据：镜像 ID */
  id: string;
  /** 下行数据：标签列表 */
  tags: string[];
  /** 下行数据：摘要列表 */
  digests: string[];
  /** 下行数据：镜像总大小（含各层，字节） */
  size_bytes: number;
  /** 下行数据：构建时间（RFC3339） */
  created: string;
  /** 下行数据：架构 */
  architecture: string;
  /** 下行数据：架构变体（如 v8） */
  variant: string;
  /** 下行数据：操作系统 */
  os: string;
  /** 下行数据：系统版本（Windows 有值） */
  os_version: string;
  /** 下行数据：作者 */
  author: string;
  /** 下行数据：镜像注释 */
  comment: string;
  /** 下行数据：最近打标签时间（RFC3339） */
  last_tag_time: string;
  /** 下行数据：入口点（空格拼接） */
  entrypoint: string;
  /** 下行数据：启动命令（空格拼接） */
  cmd: string;
  /** 下行数据：工作目录 */
  working_dir: string;
  /** 下行数据：默认运行用户 */
  user: string;
  /** 下行数据：环境变量（KEY=VALUE） */
  env: string[];
  /** 下行数据：标签（KEY=VALUE） */
  labels: string[];
  /** 下行数据：暴露端口（如 80/tcp） */
  exposed_ports: string[];
  /** 下行数据：声明的卷路径 */
  volumes: string[];
}

/** 网络 IPAM 子网配置 */
