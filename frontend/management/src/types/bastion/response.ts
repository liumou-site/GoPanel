/** 认证方式 */
import type { ListResult } from "@/types/common";

export type BastionAuthType = "password" | "key";

/** 主机状态 */
export type BastionHostStatus = "online" | "offline" | "unknown";

/** 受管主机（不含凭据明文） */
export interface BastionHost {
  /** 下行数据：主机ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：备注名 */
  name: string;
  /** 下行数据：主机地址 */
  host: string;
  /** 下行数据：SSH 端口 */
  port: number;
  /** 下行数据：登录用户名 */
  username: string;
  /** 下行数据：认证方式 password / key */
  auth_type: BastionAuthType;
  /** 是否记住（加密托管）登录凭据；false 表示连接时手动输入 */
  remember_credential: boolean;
  /** 下行数据：所属分组 UUID */
  group_uuid: string;
  /** 下行数据：备注 */
  remark: string;
  /** 下行数据：连通状态 online/offline/unknown */
  status: BastionHostStatus;
  /** 下行数据：最近一次检测时间（Unix 秒） */
  last_check_at: number;
  /** 下行数据：最近一次检测失败原因 */
  last_error: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
  /** 下行数据：是否已托管密码 */
  has_password: boolean;
  /** 下行数据：是否已托管私钥 */
  has_key: boolean;
  /** 下行数据：是否已托管私钥口令 */
  has_passphrase: boolean;
}

export type BastionHostListResult = ListResult<BastionHost>;

/** 堡垒机分组（含主机数） */
export interface BastionGroup {
  /** 下行数据：分组ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：分组名 */
  name: string;
  /** 下行数据：分组内主机数 */
  count: number;
}

/** 安全码状态 */
export interface BastionSecurityState {
  /** 下行数据：是否开启安全码防护 */
  enabled: boolean;
  /** 下行数据：是否已设置安全码 */
  has_code: boolean;
  /** 下行数据：当前会话是否已校验通过 */
  verified: boolean;
  /** 下行数据：当前操作是否要求安全码 */
  required: boolean;
}

/** 概览 */
export interface BastionStatus {
  /** 下行数据：堡垒机功能开关是否开启（[bastion] enabled，仅宿主机终端可改） */
  enabled: boolean;
  /** 下行数据：生效的配置文件路径 */
  config_file?: string;
  /** 下行数据：未开启时的开启指引（登录宿主机终端修改配置） */
  disabled_reason?: string;
  /** 下行数据：主机总数 */
  total: number;
  /** 下行数据：在线数 */
  online: number;
  /** 下行数据：离线数 */
  offline: number;
  /** 下行数据：未知状态数 */
  unknown: number;
  /** 下行数据：安全码开关与最近更新时间 */
  security: { enabled: boolean; updated_at: number };
}

/** 连通性检测结果 */
export interface BastionCheckResult {
  /** 下行数据：检测出的状态 */
  status: BastionHostStatus;
  /** 下行数据：检测说明/错误信息 */
  message: string;
}

/** 连接终端票据（一次性、短时效，用于 WebSocket 终端鉴权） */
export interface BastionConnectTicket {
  /** 下行数据：一次性票据 */
  ticket: string;
  /** 下行数据：目标主机名 */
  name: string;
  /** 下行数据：过期时间（Unix 秒） */
  expires_at: number;
}

/** 清单导入格式 */
export type BastionImportFormat = "auto" | "ssh_config" | "inventory";

/** 导入时的分组归属策略 */
export type BastionImportGroupMode = "keep" | "overwrite" | "ignore";

/** 单台主机的导入结果 */
export interface BastionImportItem {
  /** 下行数据：主机备注名 */
  name: string;
  /** 下行数据：主机地址 */
  host: string;
  /** 下行数据：SSH 端口 */
  port: number;
  /** 下行数据：来源文件行号 */
  line: number;
  /** 下行数据：处理结果 created/updated/skipped/failed */
  action: "created" | "updated" | "skipped" | "failed";
  /** 下行数据：处理说明/错误信息 */
  message: string;
}

/** 导入结果汇总 */
export interface BastionImportResult {
  /** 下行数据：实际识别的导入格式 */
  format: BastionImportFormat;
  /** 下行数据：解析到的主机总数 */
  total: number;
  /** 下行数据：新增数 */
  created: number;
  /** 下行数据：更新数 */
  updated: number;
  /** 下行数据：跳过数 */
  skipped: number;
  /** 下行数据：失败数 */
  failed: number;
  /** 下行数据：归入的分组 UUID */
  group_uuid: string;
  /** 下行数据：逐台结果明细 */
  items: BastionImportItem[];
  /** 下行数据：非致命告警列表 */
  warnings: string[];
}

/** 清单导出格式 */
export type BastionExportFormat = "ssh_config" | "inventory";

/** 导出结果（默认不含凭据，content 为清单文本） */
export interface BastionExportResult {
  /** 建议文件名；含私钥时为 zip 包名 */
  name: string;
  /** 下行数据：导出格式 */
  format: BastionExportFormat;
  /** 下行数据：导出主机数 */
  total: number;
  /** 清单文本；encoding 为 base64 时是 zip 包内容 */
  content: string;
  /** 空表示纯文本；base64 表示前端需解码为 zip */
  encoding: "" | "base64";
  /** 下行数据：非致命告警列表 */
  warnings: string[];
}

/** 本机私钥档案（面板所在机器 ~/.ssh 下的文件，不含私钥内容） */
export interface BastionLocalKey {
  /** 下行数据：文件名（如 id_ed25519） */
  name: string;
  /** 下行数据：绝对路径（如 /root/.ssh/id_ed25519） */
  path: string;
  /** 下行数据：算法类型 ssh-ed25519 / ssh-rsa … */
  type: string;
  /** 下行数据：SHA256 指纹（加密私钥且无同名公钥时为空） */
  fingerprint: string;
  /** 下行数据：备注（取自同名公钥尾部） */
  comment: string;
  /** 下行数据：是否带口令 */
  encrypted: boolean;
  /** 下行数据：是否存在同名 .pub 公钥 */
  has_pub: boolean;
  /** 下行数据：文件大小（字节） */
  size: number;
  /** 下行数据：最近修改时间（Unix 秒） */
  updated: number;
}

/** 本机私钥列表 */
export interface BastionLocalKeyList {
  /** 下行数据：私钥列表 */
  list: BastionLocalKey[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：实际使用的系统用户 */
  user: string;
  /** 下行数据：该用户家目录 */
  home: string;
  /** 下行数据：~/.ssh 目录（目标环境绝对路径） */
  ssh_dir: string;
  /** 下行数据：目录不存在等情况的提示 */
  hint: string;
  /** 下行数据：是否成功读取目录 */
  can_read: boolean;
}

/** 敏感命令规则（系统预置项 builtin=true，不可删除但可禁用） */
export interface BastionCommandRule {
  /** 下行数据：规则ID */
  id: number;
  /** 下行数据：命令或正则原文 */
  cmd: string;
  /** 下行数据：匹配方式 contains（子串）/ regex（正则） */
  match: "contains" | "regex";
  /** 下行数据：处置方式（当前固定 block） */
  action: string;
  /** 下行数据：备注（为什么禁） */
  remark: string;
  /** 下行数据：是否启用 */
  enable: boolean;
  /** 下行数据：是否系统预置 */
  builtin: boolean;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
}

/** 命令审计流水（历史命令记录，含拦截标记） */
export interface BastionCommandHit {
  /** 下行数据：记录ID */
  id: number;
  /** 下行数据：会话号 */
  session_id: string;
  /** 下行数据：面板操作者 */
  username: string;
  /** 下行数据：主机 UUID */
  host_uuid: string;
  /** 下行数据：主机名称 */
  host_name: string;
  /** 下行数据：命令行 */
  command: string;
  /** 下行数据：是否被拦截 */
  blocked: boolean;
  /** 下行数据：命中规则ID（0 表示未命中） */
  rule_id: number;
  /** 下行数据：命中规则原文 */
  rule_cmd: string;
  /** 下行数据：客户端 IP */
  client_ip: string;
  /** 下行数据：记录时间（Unix 秒） */
  created: number;
}

/** 终端水印设置 */
export interface BastionWatermark {
  /** 下行数据：是否启用 */
  enabled: boolean;
  /** 下行数据：文本模板，占位符 {user}/{host}/{ip}/{time} */
  text: string;
  /** 下行数据：不透明度百分比（5-60） */
  opacity: number;
  /** 下行数据：字号（10-32） */
  font_size: number;
  /** 下行数据：样式 diagonal / tile */
  style: "diagonal" | "tile";
}

/** 保存水印设置的入参 */
export interface BastionWatermarkInput {
  /** 上行参数：是否启用 */
  enabled: boolean;
  /** 上行参数：文本模板 */
  text: string;
  /** 上行参数：不透明度百分比 */
  opacity: number;
  /** 上行参数：字号 */
  font_size: number;
  /** 上行参数：样式 */
  style: "diagonal" | "tile";
}

/** 终端页收到 WS 文本帧： resize 回执 / 水印配置 */
export interface BastionTerminalWatermarkFrame extends BastionWatermark {
  /** 帧类型（固定 watermark） */
  type: "watermark";
}
