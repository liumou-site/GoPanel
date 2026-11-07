/** SSHFS 挂载配置与运行状态（对应后端 internal/model/sshfs.Mount） */

/** 挂载配置 */
export interface SSHFSMount {
  id: number;
  /** 显示名 */
  name: string;
  /** 远程主机（IP / 域名） */
  host: string;
  /** SSH 端口（0 = 22） */
  port: number;
  /** 登录用户（空 = 当前用户） */
  user: string;
  /** 认证方式：空 = 免密 / key / password */
  auth_mode: "" | "key" | "password";
  key_path: string;
  /** 密码密文不回传（空 = 未设置或免密） */
  password?: string;
  remote_dir: string;
  mount_point: string;
  /** 额外 sshfs -o 参数（空格分隔） */
  options: string;
  /** 开机自动挂载 */
  auto_mount: boolean;
  /** 是否启用 */
  enabled: boolean;
  /** 运行状态：mounted / unmounted */
  status: "mounted" | "unmounted";
  /** 最近一次检查 / 挂载的结论（含开机检查未挂载的原因） */
  reason: string;
  checked_at: number;
  mounted_at: number;
  created: number;
  updated: number;
}

/** 挂载配置保存请求体（密码留空 = 保留原值） */
export interface SSHFSMountUpsert {
  name?: string;
  host: string;
  port?: number;
  user?: string;
  auth_mode?: "" | "key" | "password";
  key_path?: string;
  password?: string;
  remote_dir: string;
  mount_point: string;
  options?: string[];
  auto_mount: boolean;
  enabled: boolean;
}

/** 分步检查的单步结果（后端原文，前端不做任何改写） */
export interface SSHFSCheckStep {
  /** 步骤标识：tools / connect / auth / remote_dir / mount_point */
  name: string;
  /** 中文步骤名 */
  label: string;
  /** 是否通过 */
  ok: boolean;
  /** 未通过原因 / 通过时的补充说明（含命令原始输出） */
  reason?: string;
}

/** 已保存配置的检查响应（结论落库 + 分步明细） */
export interface SSHFSCheckResponse {
  mount: SSHFSMount;
  steps: SSHFSCheckStep[];
}

/** 本机依赖工具状态 */
export interface SSHFSTools {
  sshfs: string;
  fusermount: string;
  sshpass: string;
  ssh: string;
  fuse_dev: boolean;
  ok: boolean;
  reason?: string;
}
