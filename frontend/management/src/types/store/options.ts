/**
 * 商店应用安装参数类型：参数定义 / 挂载 / 端口 / 版本渠道。
 * 与后端 internal/service/store/store_spec.go 的 StoreOption 等结构一一对应。
 */
export type StoreOptionType =
  | "string"
  | "text"
  | "password"
  | "number"
  | "boolean"
  | "select"
  | "port"
  | "url"
  | "email"
  | "path";

/** 密码字段允许字符集（空字符串 = 不限制；前端生成器默认 alphanumeric） */
export type StoreSecretCharset =
  "" | "alphanumeric" | "letters" | "digits" | "hex" | "base64";

/** 单个安装参数定义（由仓库的 app.toml 声明） */
export interface StoreOption {
  /** 下行数据：参数名（内部标识） */
  name: string;
  /** 下行数据：参数键名（写入 .env 的键） */
  key: string;
  /** 下行数据：展示名 */
  label: string;
  /** 下行数据：参数类型 */
  type: StoreOptionType;
  /** 下行数据：默认值 */
  default: string;
  /** 下行数据：是否必填 */
  required: boolean;
  /** 下行数据：是否推荐值 */
  recommended: string;
  /** 下行数据：输入占位符 */
  placeholder: string;
  /** 下行数据：说明文案 */
  description: string;
  /** 下行数据：分组名 */
  group: string;
  /** 下行数据：是否高级选项 */
  advanced: boolean;
  /** 下行数据：校验正则 */
  pattern: string;
  /** 下行数据：最小值，可选 */
  min?: number;
  /** 下行数据：最大值，可选 */
  max?: number;
  /** 下行数据：密码最小长度（按字节；仅 password），未声明时为 null */
  min_length?: number | null;
  /** 下行数据：密码最大长度（按字节；仅 password），未声明时为 null */
  max_length?: number | null;
  /** 下行数据：密码允许字符集（仅 password；空=不限） */
  charset?: StoreSecretCharset | null;
  /** 下行数据：下拉选项，可选 */
  options?: { value: string; label: string }[];
  /** 下行数据：显示条件表达式 */
  visible_when: string;
}

export interface StoreMount {
  /** 下行数据：宿主机路径 */
  host: string;
  /** 下行数据：容器内路径 */
  container: string;
  /** 下行数据：是否只读挂载 */
  read_only: boolean;
  /** 宿主机目录属主：数字 uid 或英文用户名（空 = 不调整属主） */
  uid: string;
  /** 宿主机目录属组：数字 gid 或英文组名（空 = 缺省取 uid） */
  gid: string;
  /** 配置初始化：宿主机路径不存在时从容器内该路径补齐（空 = 不同步） */
  sync_from: string;
  /** 配置初始化失败是否中断安装（缺省 false：仅告警） */
  sync_required: boolean;
}

/** 应用自定义网络声明（app.toml 的 [[networks]] 段） */
export interface StoreNetworkInfo {
  /** 网络名（compose networks 键） */
  name: string;
  /** 驱动（bridge / overlay，缺省 bridge） */
  driver: string;
  /** IPv4 子网（CIDR） */
  subnet: string;
  /** 网关（空表示由 Docker 使用子网首个可用地址） */
  gateway: string;
  /** 是否为外部已存在网络 */
  external: boolean;
  /** 接入网络 / 分配固定 IP 的服务名（可空） */
  service: string;
  /** 服务固定 IPv4（可空） */
  static_ip: string;
  /** 是否接入全部服务 */
  attach_all: boolean;
  /** 服务在该网络上的别名 */
  aliases?: string[];
}

export interface StorePort {
  /** 下行数据：宿主机端口 */
  host: string;
  /** 下行数据：容器端口 */
  container: string;
  /** 下行数据：协议 tcp/udp */
  protocol: string;
  /** 下行数据：访问类型 http/https（Web 端口，已安装列表拼接跳转 URL）/ tcp/udp（数据库、DNS 等非 Web 端口，不跳转），缺省 tcp */
  type?: "http" | "https" | "tcp" | "udp";
  /** 下行数据：端口作用说明（安装向导端口行逐条展示） */
  description?: string;
}

/** 应用声明的特殊权限（app.toml 的 [permissions] 段）：安装向导展示风险提示并要求确认。
 *  仅声明用途清单，实际能力由 compose 模板编写；ipam-go 等授权型应用需要 host 网络
 *  读取宿主机网卡 / 机器标识、NET_RAW/NET_ADMIN 做 ARP 扫描、系统文件只读挂载。 */
export interface StoreAppPermissions {
  /** 使用 host 网络模式（端口直接监听宿主机，无端口映射语义） */
  host_network: boolean;
  /** 特权容器（privileged: true） */
  privileged: boolean;
  /** 附加内核能力（NET_RAW / NET_ADMIN 等）；后端保证非空权限声明下也为 [] 而非 null */
  cap_add?: string[];
  /** 只读挂载的宿主机系统文件（如 /etc/machine-id、/sys/class/dmi/id/product_uuid） */
  system_files?: string[];
  /** 权限用途说明（展示给用户） */
  description: string;
}

/** 版本类型（渠道）定义：应用可声明多个渠道，安装时选择 */
export interface StoreChannel {
  /** 渠道名（stable / beta / dev） */
  name: string;
  /** 展示名（稳定版 / 测试版 / 开发版） */
  label: string;
  /** 该渠道对应的镜像（可引用安装参数） */
  image: string;
  /** 滚动标签：非空表示该渠道镜像 tag 固定跟随该值（如开发版 dev），不随版本 tag 变化 */
  tag?: string;
  /** 下行数据：渠道说明 */
  description: string;
  /** 是否缺省渠道 */
  default: boolean;
}

/** 数据库关联声明（app.toml 的 [database] 段）：安装时关联已有实例；SQL 类自动建库建号，Redis/valkey 复用实例访问密码 */
export interface StoreAppDatabase {
  /** 可关联的实例类型（mysql / mariadb / postgresql / redis / valkey；mariadb↔mysql、valkey↔redis 同组兼容） */
  types: string[];
  /** 默认数据库名（为空时前端回退到应用 ident） */
  name: string;
  /** 默认数据库用户名（为空时随机生成，如 ipam-go 声明 user 后安装表单预填该值） */
  user: string;
  /** 是否必须关联（false=可选：安装表单出现「使用外部数据库」勾选，默认使用应用内置存储） */
  required: boolean;
  /** 连接信息绑定的变量名（应用镜像读取的环境变量名各不相同时声明；空槽位回退 DB_* 默认名） */
  env?: StoreAppDatabaseEnv;
}

/** AI 平台账户绑定声明（app.toml 的 [ai] 段）：安装时选择已验证账户并注入密钥 */
export interface StoreAppAI {
  /** 是否必须绑定账户 */
  required: boolean;
  /** 注入变量名覆盖（空槽位回退平台 EnvKey 与标准 OPENAI_* 名） */
  env?: StoreAppAIEnv;
}

/** AI 绑定注入的变量名（app.toml 的 [ai.env] 段） */
export interface StoreAppAIEnv {
  api_key?: string;
  base_url?: string;
  model?: string;
}

/** 连接信息绑定的变量名（app.toml 的 [database.env] 段） */
export interface StoreAppDatabaseEnv {
  /** 数据库地址绑定的变量名（空=DB_HOST） */
  host?: string;
  /** 端口绑定的变量名（空=DB_PORT） */
  port?: string;
  /** 数据库名绑定的变量名（空=DB_NAME） */
  name?: string;
  /** 用户名绑定的变量名（空=DB_USER） */
  user?: string;
  /** 密码绑定的变量名（空=DB_PASSWORD） */
  password?: string;
}
