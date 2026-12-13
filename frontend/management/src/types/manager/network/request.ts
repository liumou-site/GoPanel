import type { UpstreamNodeBinding } from "./response";

export type { UpstreamNodeBinding };

export interface UpstreamFormData {
  /** 上行参数：上游组名 */
  name: string;
  /** 上行参数：协议，可选 */
  protocol?: string;
  /** 上行参数：负载均衡策略（round_robin/ip_hash/least_conn/random），可选 */
  load_balance?: string;
  /** 上行参数：默认权重，可选 */
  weight?: number;
  /** 上行参数：最大失败次数，可选 */
  max_fails?: number;
  /** 上行参数：失败超时时间（秒），可选 */
  fail_timeout?: number;
  /** 上行参数：健康检查开关，可选 */
  health_check?: string;
  /** 上行参数：健康检查路径，可选 */
  health_path?: string;
  /** 上行参数：启用状态，可选 */
  status?: string;
  /** 上行参数：备注，可选 */
  remark?: string;
}

/** 上游提交数据（含节点绑定列表；节点是全局资源，权重/备用在绑定上配置） */
export type UpstreamSubmitData = UpstreamFormData & {
  /** 上行参数：绑定的后端节点列表（node_uuid + 权重 + 备用），可选 */
  bindings?: UpstreamNodeBinding[];
};

export interface ProxyFormData {
  /** 上行参数：站点名 */
  name: string;
  /** 网站类型：reverse/static/sub_site/tcp_udp */
  type?: string;
  /** 上行参数：监听端口 */
  listen_port: number;
  /** 上行参数：域名，可选 */
  domain?: string;
  /** 上行参数：路径，可选 */
  path?: string;
  /** 上行参数：协议，可选 */
  protocol?: string;
  /** 上行参数：绑定的上游组UUID（单上游；反向代理/子网站必填，负载均衡由上游组管理） */
  upstream_uuid?: string;
  /** 上行参数：是否启用 SSL，可选 */
  ssl_enabled?: string;
  /** 上行参数：Caddy 自动签发公网证书（on/off，ACME），可选 */
  ssl_auto?: string;
  /** 上行参数：引用证书UUID，可选 */
  ssl_cert_uuid?: string;
  /** 上行参数：启用状态，可选 */
  status?: string;
  /** 上行参数：备注，可选 */
  remark?: string;
  /** 静态网站：站点根目录 */
  site_dir?: string;
  /** 静态网站：默认文档（逗号分隔） */
  index_files?: string;
  /** TCP/UDP 代理：协议 tcp/udp */
  proxy_protocol?: string;
  /** TCP/UDP 代理：转发目标 host:port */
  proxy_target?: string;
  /** 高级配置：追加进站点块的配置片段（nginx 指令 / caddy 指令 / OpenResty Lua） */
  extra_config?: string;
  /** 结构化高级配置 JSON（能力键 → 参数对象；空串表示未配置，后端按引擎校验） */
  advanced_config?: string;
  /** 授权访问开关（on/off） */
  auth_enabled?: string;
  /** 授权访问认证提示语 */
  auth_realm?: string;
  /** 授权用户列表（表单态为行数组，提交前由表单序列化为 JSON 字符串） */
  auth_users?: { username: string; password?: string }[];
  /** 子网站：父站点 UUID */
  parent_uuid?: string;
  /** 部署目标服务键（如 caddy@native）；新增必选，编辑时后端沿用原目标 */
  deploy_target?: string;
}
