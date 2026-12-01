export interface StoreRepoFormData {
  /** 上行参数：应用仓库备注名 */
  name: string;
  /** 上行参数：仓库地址（git URL） */
  url: string;
  /** 上行参数：分支名，可选 */
  branch?: string;
  /** 上行参数：描述，可选 */
  description?: string;
  /** 上行参数：是否启用，可选 */
  enabled?: string;
  /** 上行参数：优先级（数字越小越靠前），可选 */
  priority?: number;
}

/** 上行参数：安装时的数据库关联信息（应用声明 [database] / [[databases]] 时必填） */
export interface StoreApplyDatabaseInput {
  /** 声明组下标（[[databases]] 多组时区分条目；单组缺省 0） */
  index: number;
  /** 数据库实例 UUID（db_database.uuid） */
  instance_uuid: string;
  /** 数据库名（空串时后端取应用声明的默认库名） */
  name: string;
  /** 数据库用户名（空串时后端随机生成） */
  username: string;
  /** 数据库密码（空串时后端随机生成） */
  password: string;
}

/** 自定义环境变量（安装时追加，并入 .env 与编排 environment） */
export interface StoreEnvVarInput {
  /** 上行参数：变量名（字母数字下划线，不以数字开头） */
  name: string;
  /** 上行参数：变量值 */
  value: string;
}

/**
 * 上行参数：挂载配置（每行一条）。
 * 宿主机路径以应用声明的默认值回填、允许修改；容器路径由应用声明（只读展示）；
 * 新建行需自行填写容器路径。属主 / 属组支持数字 ID 或英文名称（不含特殊符号），
 * 面板会创建宿主机目录（mkdir -p）并调整属主。
 */
export interface StoreMountInput {
  /** 宿主机路径（相对应用工作目录或绝对路径） */
  host: string;
  /** 容器内路径 */
  container: string;
  /** 属主：数字 uid 或英文用户名（空 = 不调整属主） */
  uid: string;
  /** 属组：数字 gid 或英文组名（空 = 缺省取 uid） */
  gid: string;
  /** 是否只读挂载（缺省沿用应用声明的 read_only，默认可读写） */
  read_only?: boolean;
}

/** 安装端口与防火墙开放选项（参考 1Panel 安装表单的 allowPort）：按应用 [[ports]] 声明渲染 */
export interface StoreApplyPortInput {
  /** 宿主机端口（支持 ${VAR} 安装参数占位，如 ${HTTP_PORT}） */
  host: string;
  /** 容器内端口：后端据此裁剪被用户删除的 [[ports]] 映射；空值仅兼容旧版提交 */
  container: string;
  /** 协议 tcp / udp（空 = tcp） */
  protocol: string;
  /** 是否同步在系统防火墙放行该端口 */
  open_firewall: boolean;
  /** 是否自动创建上游资产（反向代理可直接绑定该后端） */
  create_upstream: boolean;
  /** 是否自动创建后端节点资产（与上游是两个独立资产） */
  create_backend_node: boolean;
}
