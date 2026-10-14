/**
 * 编排 / 终端票据 / Docker 守护进程相关响应类型
 *
 * 从 response.ts 拆出（单文件 ≤ 300 行门禁，ISSUE #41）；response.ts 仍原样
 * 转出这些类型，既有 import 路径不受影响。
 */

/** 编排项目 .env 环境变量视图（项目级，直接读写同目录 .env 文件） */
export interface DockerComposeEnv {
  /** 下行数据：项目名 */
  name: string;
  /** 编排目录（宿主机路径） */
  dir: string;
  /** .env 文件（宿主机路径） */
  env_path: string;
  /** .env 是否存在 */
  exists: boolean;
  /** .env 文件内容（KEY=VALUE 文本，明文） */
  content: string;
  /** 脱敏模板文件名（.env.example，与 .env 同目录） */
  example: string;
}

/** 编排目录浏览条目 */
export interface DockerComposeDirEntry {
  /** 下行数据：条目名 */
  name: string;
  /** 下行数据：是否为目录 */
  is_dir: boolean;
  /** 下行数据：大小（字节） */
  size: number;
  /** 下行数据：权限模式文本 */
  mode: string;
  /** 下行数据：修改时间文本 */
  mod_time: string;
}

/** 编排目录浏览视图 */
export interface DockerComposeDir {
  /** 下行数据：项目名 */
  name: string;
  /** 当前所在子目录（相对项目目录，根为 ""） */
  dir: string;
  /** 下行数据：条目列表 */
  entries: DockerComposeDirEntry[];
}

/** 编排目录下文件内容视图（只读查看） */
export interface DockerComposeFileView {
  /** 下行数据：文件名 */
  name: string;
  /** 下行数据：相对项目目录路径 */
  sub_path: string;
  /** 下行数据：大小（字节） */
  size: number;
  /** 下行数据：文件内容 */
  content: string;
}

/**
 * 导入镜像（上传 docker save 导出的 tar/tar.gz 归档）结果。
 *
 * 归档上限 2GiB、引擎侧解包常见数分钟，接口只负责创建后台任务：
 * 载入进度由任务日志文件（<task_id>_docker.task）实时提供。
 */
export interface DockerImageImportResult {
  /** 后台导入任务 ID（进度 / 日志走任务中心与 /tasks/:id/logs） */
  task_id: string;
  /** 上传的归档文件名 */
  file: string;
}

/** 容器终端一次性票据 */
export interface DockerTerminalTicket {
  /** 下行数据：一次性票据 */
  ticket: string;
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：过期时间（Unix 秒） */
  expires_at: number;
}
