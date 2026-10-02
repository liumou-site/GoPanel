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
  /** 数据库实例 ID（db_database.id） */
  instance_id: number;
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
