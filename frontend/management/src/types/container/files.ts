/** 容器文件管理类型（与后端 model/container/files.go 对齐） */
export interface ContainerFileEntry {
  name: string;
  path: string;
  is_dir: boolean;
  size: number;
  mode: string;
  mod_time: number;
  link_target?: string;
}

export interface ContainerFileList {
  path: string;
  entries: ContainerFileEntry[];
}
