/** Docker 编排项目 API（自 container.ts 拆分，多引擎：列表按 engine 过滤，操作带 endpoint） */
import { request } from "@/api/client";
import type {
  DockerComposeDir,
  DockerComposeEnv,
  DockerComposeFileView,
  DockerComposeItem,
} from "@/types/container/response";
import type { DockerComposeLogs, DockerLogQuery } from "@/types/container/logs";

/** 编排项目列表；engine 非空时只查该引擎类型（留空=全部引擎聚合） */
export function getDockerComposeProjects(engine = "") {
  return request<DockerComposeItem[]>({
    url: "/manager/container/compose",
    method: "GET",
    params: { engine: engine || undefined },
  });
}

/** 创建自定义编排：校验后创建后台任务（写文件 + 拉取镜像 + 启动服务），返回任务 ID */
export function createDockerCompose(data: {
  name: string;
  content: string;
  endpoint?: string;
  engine?: string;
  /** 编排变量（写入项目目录 .env） */
  variables?: Record<string, string>;
}) {
  return request<{ name: string; task_id: string }>({
    url: "/manager/container/compose_create",
    method: "POST",
    data,
  });
}

/** 编排操作（start/stop/down）；endpoint 为项目所属引擎端点 */
export function dockerComposeAction(
  name: string,
  action: string,
  endpoint?: string,
) {
  return request<void>({
    url: "/manager/container/compose_action",
    method: "POST",
    params: { name, action, endpoint: endpoint || undefined },
  });
}

/** 快捷重建编排：不改编排 YAML，pull=true 时逐镜像拉取最新镜像再强制重建容器 */
export interface DockerComposeRecreateResult {
  /** 下行数据：后台任务 ID（任务进度弹窗 / 任务中心轮询） */
  task_id: string;
}

export function recreateDockerCompose(
  name: string,
  pull: boolean,
  endpoint?: string,
) {
  return request<DockerComposeRecreateResult>({
    url: "/manager/container/compose_recreate",
    method: "POST",
    data: { name, pull, endpoint },
  });
}

/** 删除编排：清理容器（总是）；编排文件、编排目录与关联镜像按勾选删除 */
export function deleteDockerCompose(
  name: string,
  removeFiles = false,
  removeDir = false,
  removeImages = false,
  endpoint?: string,
) {
  return request<void>({
    url: "/manager/container/compose_delete",
    method: "POST",
    params: {
      name,
      remove_files: removeFiles ? 1 : 0,
      remove_dir: removeDir ? 1 : 0,
      remove_images: removeImages ? 1 : 0,
      endpoint: endpoint || undefined,
    },
  });
}

/** 编排项目下的容器 */
export interface DockerComposeContainer {
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：容器ID */
  id: string;
  /** 下行数据：镜像 */
  image: string;
  /** 下行数据：容器状态 */
  state: string;
  /** 下行数据：详细状态文本 */
  status: string;
  /** 下行数据：所属服务名 */
  service: string;
}

export function getDockerComposeContainers(name: string, endpoint?: string) {
  return request<DockerComposeContainer[]>({
    url: "/manager/container/compose_containers",
    method: "GET",
    params: { name, endpoint: endpoint || undefined },
  });
}

/** 保存编排项目的 compose YAML 文件；force=true 时无论配置是否修改都强制拉取新镜像并重建容器 */
export function saveDockerComposeFile(
  name: string,
  content: string,
  force = false,
  endpoint?: string,
) {
  return request<DockerComposeFile>({
    url: "/manager/container/compose_file",
    method: "PUT",
    data: { name, content, force, endpoint },
  });
}

/** 编排项目日志（一次性聚合；实时追踪用 openDockerLogStream） */
export function getDockerComposeLogs(
  name: string,
  opts: DockerLogQuery = {},
  endpoint?: string,
) {
  return request<DockerComposeLogs>({
    url: "/manager/container/compose_logs",
    method: "GET",
    params: { name, endpoint: endpoint || undefined, ...opts },
  });
}

/** 编排项目环境变量（项目级 .env 文件内容） */
export function getDockerComposeEnv(name: string, endpoint?: string) {
  return request<DockerComposeEnv>({
    url: "/manager/container/compose_env",
    method: "GET",
    params: { name, endpoint: endpoint || undefined },
  });
}

/** 保存编排项目的 .env 环境变量文件（KEY=VALUE 文本） */
export function saveDockerComposeEnv(
  name: string,
  content: string,
  endpoint?: string,
) {
  return request<DockerComposeEnv>({
    url: "/manager/container/compose_env",
    method: "PUT",
    data: { name, content, endpoint },
  });
}

/** 浏览编排项目所在目录（sub 为相对子路径，默认根） */
export function listDockerComposeDir(
  name: string,
  sub = "",
  endpoint?: string,
) {
  return request<DockerComposeDir>({
    url: "/manager/container/compose_dir",
    method: "GET",
    params: { name, sub, endpoint: endpoint || undefined },
  });
}

/** 读取编排项目目录下指定相对路径的文本文件（只读） */
export function readDockerComposeFile(
  name: string,
  sub: string,
  endpoint?: string,
) {
  return request<DockerComposeFileView>({
    url: "/manager/container/compose_file_read",
    method: "GET",
    params: { name, sub, endpoint: endpoint || undefined },
  });
}

/** 编排项目的 YAML 文件内容 */
export interface DockerComposeFile {
  /** 下行数据：项目名 */
  name: string;
  /** 下行数据：compose 配置文件路径 */
  config_file: string;
  /** 下行数据：YAML 文件内容 */
  content: string;
  /** 下行数据：force=true 时创建的后台更新任务 ID（弹窗 / 任务中心轮询进度用） */
  task_id?: string;
}

export function getDockerComposeFile(name: string, endpoint?: string) {
  return request<DockerComposeFile>({
    url: "/manager/container/compose_file",
    method: "GET",
    params: { name, endpoint: endpoint || undefined },
  });
}

/** 编排项目目录的宿主机绝对路径（用于跳转文件管理定位） */
export function getDockerComposeDirHost(name: string, endpoint?: string) {
  return request<{ dir: string }>({
    url: "/manager/container/compose_dir_host",
    method: "GET",
    params: { name, endpoint: endpoint || undefined },
  });
}

/** 编排项目可跳转的宿主机映射端口（后端从 compose YAML 解析） */
export interface DockerComposePortLink {
  /** 所属 compose 服务名 */
  service: string;
  /** 宿主机端口（跳转地址用） */
  host_port: number;
  /** 容器内端口 */
  target_port: number;
  /** 访问协议类型：http / https */
  type: "http" | "https";
}

/** 查询编排项目宿主机映射端口的访问链接（仅 TCP 固定映射，UDP / 随机端口不返回） */
export function getDockerComposePorts(name: string, endpoint?: string) {
  return request<DockerComposePortLink[]>({
    url: "/manager/container/compose_ports",
    method: "GET",
    params: { project: name, endpoint: endpoint || undefined },
  });
}
