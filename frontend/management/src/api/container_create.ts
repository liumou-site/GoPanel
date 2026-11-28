/** Docker 创建容器 API（自 container.ts 拆分） */
import { request } from "@/api/client";

/** 创建容器的端口映射 */
export interface DockerCreatePort {
  host_ip?: string;
  /** 宿主端口，空串 = 随机分配 */
  host_port: string;
  container_port: string;
  protocol: string;
}

/** 创建容器的存储挂载（host_path 支持宿主目录或命名卷） */
export interface DockerCreateMount {
  host_path: string;
  container_path: string;
  /** ro / rw / 空串 */
  mode: string;
}

/** 创建容器的键值对（环境变量 / 标签 / 额外 hosts） */
export interface DockerCreateKV {
  key: string;
  value: string;
}

/** 创建容器入参（对齐 1Panel 创建容器表单的主干能力） */
export interface DockerCreateContainerInput {
  /** 目标引擎端点；留空使用当前默认引擎 */
  endpoint?: string;
  name: string;
  image: string;
  force_pull?: boolean;
  auto_remove?: boolean;
  publish_all?: boolean;
  ports?: DockerCreatePort[];
  mounts?: DockerCreateMount[];
  env?: DockerCreateKV[];
  labels?: DockerCreateKV[];
  /** 加入的网络名（留空使用 Docker 默认 bridge） */
  network?: string;
  /** 固定 IPv4（仅在指定自定义网络时生效；须落在该网络子网内且未被占用） */
  static_ip?: string;
  aliases?: string[];
  hostname?: string;
  extra_hosts?: DockerCreateKV[];
  cmd?: string[];
  entrypoint?: string[];
  working_dir?: string;
  user?: string;
  tty?: boolean;
  open_stdin?: boolean;
  privileged?: boolean;
  cpu_shares?: number;
  nano_cpus?: number;
  memory_mb?: number;
  restart?: string;
}

/** 创建容器：校验后创建后台任务（镜像检查/拉取 + 创建 + 启动），返回任务 ID */
export function createDockerContainer(data: DockerCreateContainerInput) {
  return request<{ name: string; task_id: string }>({
    url: "/manager/container/container_create",
    method: "POST",
    data,
  });
}
