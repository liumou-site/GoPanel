export interface ConfigImportResult {
  /** 下行数据：操作结果说明 */
  message: string;
  /** 下行数据：备份文件路径，可选 */
  backupPath?: string;
}

export interface OpsMessage {
  /** 下行数据：操作结果说明 */
  message: string;
}

/** 单个路径的解析结果 */
export interface PathCandidate {
  /** 下行数据：路径项键名 */
  key: string;
  /** 下行数据：服务类型 nginx/caddy */
  server_kind: string;
  /** 下行数据：路径类型 config/html */
  path_kind: string;
  /** 下行数据：当前路径 */
  path: string;
  /** 下行数据：路径来源 */
  source: string;
  /** 下行数据：是否自动探测 */
  auto_detect: boolean;
  /** 下行数据：路径是否存在 */
  exists: boolean;
  /** 下行数据：候选路径列表 */
  candidates: string[];
  /** 下行数据：默认路径 */
  default_path: string;
}

/** 一套服务（nginx / caddy）的生效路径 */
export interface ServicePaths {
  /** 下行数据：服务类型 */
  server_kind: string;
  /** 下行数据：配置目录 */
  config_dir: string;
  /** 下行数据：站点根目录 */
  html_dir: string;
  /** 下行数据：配置目录来源 */
  config_source: string;
  /** 下行数据：站点目录来源 */
  html_source: string;
  /** 下行数据：配置目录是否自动探测 */
  config_detected: boolean;
  /** 下行数据：站点目录是否自动探测 */
  html_detected: boolean;
}

/** 面板生效的全部路径 */
export interface ConfigPaths {
  /** 下行数据：nginx 路径 */
  nginx: ServicePaths;
  /** 下行数据：openresty 路径 */
  openresty: ServicePaths;
  /** 下行数据：caddy 路径 */
  caddy: ServicePaths;
  /** 已保存的自定义路径，键为 `<服务>.<路径类型>`，如 nginx.config / caddy.html */
  custom: Record<string, string>;
  /** 下行数据：各路径项候选列表 */
  candidates: Record<string, string[]>;
  /** 下行数据：各路径项解析详情 */
  detail: Record<string, PathCandidate>;
  /** 下行数据：是否自动探测 */
  auto_detect: boolean;
  /** 下行数据：探测到的路径 */
  detected: Record<string, string>;
  /** 下行数据：探测到的路径数 */
  detected_count: number;
}

/** 服务类型（配置同步的目标服务，续见 config_files.ts） */
export type SyncKind = "nginx" | "openresty" | "caddy" | "all" | "";
