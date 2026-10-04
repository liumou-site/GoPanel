/** 文件管理域类型（与后端 internal/model/file 的 Responses.go 一一对应） */

/** 文件类型：目录 / 普通文件 / 符号链接 / 其它 */
export type FileKind = "dir" | "file" | "symlink" | "other";

/** 目录项 */
export interface FileEntry {
  /** 下行数据：条目名 */
  name: string;
  /** 下行数据：条目相对路径 */
  path: string;
  /** 下行数据：文件类型 */
  kind: FileKind;
  /** 下行数据：大小（字节） */
  size: number;
  /** 下行数据：权限模式文本（如 rwxr-xr-x） */
  mode: string;
  /** 下行数据：权限模式八进制（如 755） */
  mode_octal: string;
  /** 下行数据：修改时间文本 */
  mod_time: string;
  /** 下行数据：是否为符号链接 */
  is_symlink: boolean;
  /** 下行数据：是否只读 */
  is_readonly: boolean;
  /** 是否可在线编辑（后端按扩展名 + NUL 字节探测） */
  is_text: boolean;
  /** 是否受支持的压缩包 */
  is_archive: boolean;
}

/** 目录浏览结果 */
export interface FileDirView {
  /** 下行数据：当前目录相对路径 */
  path: string;
  /** 下行数据：当前目录绝对路径 */
  abs_path: string;
  /** 下行数据：上级目录相对路径 */
  parent: string;
  /** 下行数据：当前目录名 */
  name: string;
  /** 下行数据：文件管理根目录 */
  root: string;
  /** 下行数据：全部白名单目录（主根 + 附加；主根内路径为相对形态，附加目录内为绝对形态） */
  roots?: FileRootEntry[];
  /** 下行数据：条目总数 */
  total: number;
  /** 下行数据：目录数 */
  dir_count: number;
  /** 下行数据：文件数 */
  file_count: number;
  /** 下行数据：目录项列表 */
  entries: FileEntry[];
  /** 下行数据：列表是否被截断 */
  truncated: boolean;
  /** 下行数据：当前目录是否可写 */
  can_write: boolean;
  /** 下行数据：当前目录是否可执行/进入 */
  can_execute: boolean;
}

/** 文本文件内容 */
export interface FileContentView {
  /** 下行数据：文件相对路径 */
  path: string;
  /** 下行数据：文件绝对路径 */
  abs_path: string;
  /** 下行数据：文件名 */
  name: string;
  /** 下行数据：大小（字节） */
  size: number;
  /** 下行数据：修改时间文本 */
  mod_time: string;
  /** 下行数据：文件文本内容 */
  content: string;
  /** 下行数据：内容是否被截断 */
  truncated: boolean;
  /** 下行数据：文件编码 */
  encoding: string;
}

/** 白名单目录条目（主根与附加白名单目录，路径栏切换数据源） */
export interface FileRootEntry {
  /** 目录绝对路径（主根在前） */
  path: string;
  /** 展示名（目录名） */
  name: string;
}

/** 文件管理根目录信息 */
export interface FileRootInfo {
  /** 下行数据：根目录路径 */
  root: string;
  /** 下行数据：根目录名 */
  name: string;
  /** 下行数据：是否只读 */
  readonly: boolean;
  /** 下行数据：全部白名单目录（主根 + 附加，如商店应用持久化目录） */
  roots?: FileRootEntry[];
}

/** 容量统计结果 */
export interface FileUsage {
  /** 下行数据：统计路径 */
  path: string;
  /** 下行数据：统计绝对路径 */
  abs_path: string;
  /** 下行数据：总大小（字节） */
  bytes: number;
  /** 下行数据：文件数 */
  file_count: number;
  /** 下行数据：目录数 */
  dir_count: number;
  /** 下行数据：统计耗时（毫秒） */
  elapsed: number;
}

/** 单路径操作结果 */
export interface FileTargetResult {
  /** 下行数据：操作后路径 */
  path: string;
  /** 下行数据：文件名 */
  name: string;
}

/** 批量操作结果 */
export interface FileBatchResult {
  /** 下行数据：成功路径列表 */
  succeeded: string[];
  /** 下行数据：失败路径列表 */
  failed: string[];
}

/** 绝对路径定位结果 */
export interface FileLocateResult {
  /** 下行数据：定位到的绝对路径 */
  path: string;
}
