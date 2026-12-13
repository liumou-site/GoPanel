/**
 * proxy.ts 反向代理（网站管理）域的下行类型。
 *
 * 自 response.ts 拆分（文件行数限制），消费方直接从本文件导入。
 */
import type { ListResult } from "@/types/common";

export interface ProxyItem {
  /** 综合视图补充：所属节点 UUID（空表示本机，服务端不返回） */
  node_uuid?: string;
  /** 综合视图补充：所属节点名称（本机为「本机」） */
  node_name?: string;
  /** 下行数据：站点ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：站点名 */
  name: string;
  /** 网站类型：reverse/static/sub_site/tcp_udp */
  type: string;
  /** 下行数据：监听端口 */
  listen_port: number;
  /** 下行数据：域名 */
  domain: string;
  /** 下行数据：路径 */
  path: string;
  /** 下行数据：协议 */
  protocol: string;
  /** 绑定的上游组UUID（单上游；反向代理/子网站必填，负载均衡由上游组管理） */
  upstream_uuid?: string;
  /** 下行数据：是否启用 SSL */
  ssl_enabled: string;
  /** Caddy 自动签发公网证书（on/off，ACME；仅 Caddy 目标且需域名） */
  ssl_auto?: string;
  /** 引用的托管证书 UUID（启用 SSL 时必选；Caddy 可开启自动签发代替） */
  ssl_cert_uuid?: string;
  /** 引用证书名称（后端回填，只读） */
  ssl_cert_name?: string;
  /** 下行数据：启用状态 */
  status: string;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：高级配置片段（专家模式自由文本） */
  extra_config?: string;
  /** 下行数据：结构化高级配置 JSON（能力键 → 参数对象，见 webengine.Advanced） */
  advanced_config?: string;
  /** 下行数据：授权访问开关（on/off） */
  auth_enabled?: string;
  /** 下行数据：授权访问认证提示语 */
  auth_realm?: string;
  /** 下行数据：授权用户名列表（不含密码） */
  auth_user_names?: string[];
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
  /** 绑定的上游节点 dial 汇总（host:port，空格分隔） */
  dial?: string;
  /** 静态网站：站点根目录 */
  site_dir?: string;
  /** 静态网站：默认文档（逗号分隔） */
  index_files?: string;
  /** TCP/UDP 代理：协议 tcp/udp */
  proxy_protocol?: string;
  /** TCP/UDP 代理：转发目标 host:port */
  proxy_target?: string;
  /** 子网站：父站点 UUID */
  parent_uuid?: string;
  /** 下行数据：最近一次落盘的配置文件（宿主机路径，空=未落盘） */
  conf_file?: string;
  /** 下行数据：落盘目标键（如 nginx@native / openresty@docker:openresty） */
  deploy_target?: string;
}

export type ProxyListResult = ListResult<ProxyItem>;

export interface ProxyDetailResult {
  /** 下行数据：站点详情 */
  proxy: ProxyItem;
  /** 下行数据：绑定的上游组（空 = 未绑定） */
  upstream?: {
    /** 上游组UUID */
    uuid: string;
    /** 上游组名 */
    name: string;
    /** 协议 */
    protocol: string;
    /** 在线状态 */
    online: string;
    /** 节点 dial 汇总（host:port，空格分隔） */
    dial: string;
  } | null;
}

/** 网站当前 Web 网关服务详情与性能快照 */
export interface ProxyGatewayDetail {
  key: string;
  kind: string;
  display_name: string;
  run_mode: string;
  unit?: string;
  container?: string;
  container_id?: string;
  network_mode?: string;
  conf_dir?: string;
  version?: string;
  installed: boolean;
  running: boolean;
  writable: boolean;
  pid?: number;
  /** 进程树平均 CPU 使用率（100 = 一个逻辑核） */
  cpu_percent: number;
  memory_rss_bytes: number;
  process_count: number;
  worker_count: number;
  thread_count: number;
  uptime_seconds: number;
  connections: number;
  collected_at: number;
  metrics_available: boolean;
  metrics_error?: string;
  warning?: string;
}

/** 单个网站服务（nginx / openresty / caddy）的安装运行状态 */
export interface ProxyServiceItem {
  /** 下行数据：是否已安装（宿主机二进制或容器存在） */
  installed: boolean;
  /** 下行数据：是否运行中（宿主机进程或容器 running） */
  running: boolean;
  /** 下行数据：运行形态 native / docker（空 = 未安装） */
  run_mode?: string;
  /** 下行数据：容器名（docker 形态） */
  container?: string;
  /** 下行数据：容器镜像（docker 形态，版本参考） */
  image?: string;
}

/** 网站服务状态 + 默认服务结果 */
export interface ProxyServerStatusResult {
  /** 下行数据：各服务状态 */
  services: {
    /** nginx 服务状态 */
    nginx: ProxyServiceItem;
    /** openresty 服务状态 */
    openresty: ProxyServiceItem;
    /** caddy 服务状态 */
    caddy: ProxyServiceItem;
  };
  /** 当前默认服务：nginx / openresty / caddy / 空（未设置且需用户选择） */
  default: string;
  /** 默认服务是否由自动检测设置（仅一个服务运行） */
  auto: boolean;
}

/** 网站配置预览/导出结果 */
export interface ProxyConfigPreview {
  /** 下行数据：配置文本 */
  content: string;
  /** 下行数据：配置类型 */
  type: string;
  /** 下行数据：建议文件名 */
  filename: string;
}

/** 站点配置可落盘的目标服务（宿主机 / 容器两种形态分别一条） */
export interface WebServerTarget {
  /** 下行数据：服务类型 nginx / openresty / caddy */
  kind: string;
  /** 下行数据：展示名 */
  display_name: string;
  /** 下行数据：运行形态 native / docker */
  run_mode: string;
  /** 下行数据：systemd unit（native） */
  unit: string;
  /** 下行数据：容器名（docker） */
  container: string;
  /** 下行数据：容器 ID（docker） */
  container_id: string;
  /** 下行数据：容器内配置目录（docker；native 同 conf_dir） */
  logical_dir: string;
  /** 下行数据：宿主机视角的站点配置目录（写入目标） */
  conf_dir: string;
  /** 下行数据：服务已安装 */
  installed: boolean;
  /** 下行数据：服务运行中 */
  running: boolean;
  /** 下行数据：配置目录可写 */
  writable: boolean;
  /** 下行数据：服务版本 */
  version: string;
  /** 下行数据：探测提示（如主配置缺 include） */
  warning: string;
  /** 目标唯一键（kind@run_mode[:container]） */
  key: string;
}

/** 高级能力参数定义（后端 webengine.Param，驱动前端控件） */
export interface CapabilityParam {
  /** 参数键（advanced_config 内的字段名） */
  key: string;
  /** 展示名 */
  label: string;
  /** 控件类型：bool/int/text/tags/enum/rewrite_rules/redirect_rules */
  type: string;
  /** 新建时的默认值 */
  default?: unknown;
  /** 整数下限 */
  min?: number;
  /** 整数上限 */
  max?: number;
  /** 枚举选项（label 缺省时按 value 展示） */
  options?: { value: string; label?: string }[];
  /** 参数说明（含引擎差异提示） */
  hint?: string;
  /** 启用能力后必填 */
  required?: boolean;
}

/** 一项网站高级能力（后端 webengine.Capability） */
export interface EngineCapability {
  /** 能力键（advanced_config 顶层键） */
  key: string;
  /** 展示名 */
  label: string;
  /** 能力说明 */
  desc: string;
  /** 分组：security/routing/performance */
  group: string;
  /** 支持的引擎 */
  engines: string[];
  /** 支持的站点类型 */
  site_types: string[];
  /** 参数定义 */
  params: CapabilityParam[];
}

/** GET /proxy/capabilities 响应：目标引擎 + 该引擎/站点类型下可用的能力 */
export interface ProxyCapabilitiesResult {
  /** 目标引擎（nginx/openresty/caddy） */
  engine: string;
  /** 可用能力清单（不支持的不下发） */
  capabilities: EngineCapability[];
}

/** 单个站点落盘结果 */
export interface ProxyApplyResult {
  /** 下行数据：站点 UUID */
  proxy_uuid: string;
  /** 下行数据：目标键 */
  target: string;
  /** 下行数据：服务类型 */
  kind: string;
  /** 下行数据：运行形态 */
  run_mode: string;
  /** 下行数据：落盘文件（宿主机路径） */
  conf_file: string;
  /** 下行数据：是否已重载服务 */
  reloaded: boolean;
  /** 下行数据：伴随提示 */
  warning: string;
}

/** 全量落盘结果 */
export interface ProxyApplyAllResult {
  /** 下行数据：目标键 */
  target: string;
  /** 下行数据：写入目录 */
  conf_dir: string;
  /** 下行数据：本次写出的站点数 */
  applied: number;
  /** 下行数据：内容一致未重写的站点数 */
  unchanged: number;
  /** 下行数据：失败的站点数 */
  failed: number;
  /** 下行数据：是否已重载服务 */
  reloaded: boolean;
  /** 下行数据：失败明细 */
  errors: string[];
  /** 下行数据：逐站点结果 */
  results: ProxyApplyResult[];
}

/** 站点扫描同步结果（POST /proxy/scan） */
export interface ProxySiteSyncResult {
  /** 扫描的目标服务数 */
  targets: number;
  /** 新入库站点数 */
  imported: number;
  /** 字段有更新的记录数 */
  updated: number;
  /** 配置文件已消失而清理的记录数 */
  removed: number;
  /** 从主配置拆分为片段文件的 caddy 站点数 */
  migrated?: number;
  /** 无法按站点粒度纳管而跳过的站点数（主配置内嵌，如 Caddyfile） */
  skipped: number;
  /** 各目标扫描错误 */
  errors?: string[];
}
