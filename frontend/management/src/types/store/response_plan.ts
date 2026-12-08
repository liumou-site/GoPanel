/**
 * 商店安装计划响应类型（plan 接口返回的编排计划、数据库关联概要、
 * 挂载与二进制应用计划）。应用与仓库类型见 ./response。
 */
import type { StoreAppPermissions } from "./options";

/** 安装计划中的数据库关联概要（不回传密码，密码在 vars/.env 中） */
export interface StorePlanDatabase {
  /** 数据库实例 UUID */
  instance_uuid: string;
  /** 实例名称 */
  instance_name: string;
  /** 实例类型（mysql / mariadb） */
  type: string;
  /** 实例来源（local = 本机容器 / remote = 远程） */
  from: string;
  /** 注入 DB_HOST 的连接地址 */
  host: string;
  /** 注入 DB_PORT 的端口 */
  port: number;
  /** 将创建的数据库名 */
  name: string;
  /** 将创建的数据库用户名 */
  username: string;
}

/** 安装前需要准备权限的挂载目录（按声明 uid/gid 调整宿主机目录属主） */
export interface StorePlanMount {
  /** 声明的挂载路径（原样展示） */
  host: string;
  /** 实际处理的宿主机绝对路径 */
  dir: string;
  /** 目标属主：数字 uid 或英文用户名（原样展示） */
  uid: string;
  /** 目标属组：数字 gid 或英文组名（原样展示，空 = 缺省取 uid） */
  gid: string;
}

/** 安装时从容器补齐的宿主机路径（配置初始化：宿主机原本不存在才复制） */
export interface StorePlanSync {
  /** 应用声明的宿主机挂载点（原样展示） */
  host: string;
  /** 宿主机实际目标路径 */
  dir: string;
  /** 容器内源路径（应用声明的 [volumes.sync].from） */
  source: string;
  /** 同步失败是否中断安装 */
  required: boolean;
}

export interface StorePlanResult {
  /** 下行数据：应用标识 */
  ident: string;
  /** 下行数据：版本号 */
  version: string;
  /** 下行数据：compose 编排内容 */
  compose: string;
  /** 明文变量文件路径（统一规范：编排文件同目录的 .env） */
  env_file: string;
  /** 统一规范下 .env 的最终明文内容（含已有条目与注释） */
  env_content?: string;
  /** 脱敏模板文件路径（.env.example） */
  example_file?: string;
  /** 本次真正写入 .env 的键（值未变化的不计入） */
  env_written?: string[];
  /** 下行数据：安装参数键值 */
  vars: Record<string, string>;
  /** 下行数据：告警列表 */
  warnings: string[];
  /** 宿主机端口占用冲突（其它进程 / 容器占用应用声明的端口；非空时安装任务会中止） */
  port_conflicts?: string[];
  /** 下行数据：数据库关联概要列表（声明了关联且已选实例时返回，按组排列），可选 */
  databases?: StorePlanDatabase[];
  /** 安装前会调整属主的挂载目录 */
  mounts?: StorePlanMount[];
  /** 安装时会从容器补齐的宿主机路径（配置初始化，[volumes.sync] 声明且宿主机缺失） */
  syncs?: StorePlanSync[];
  /** 返回的编排文件是否为用户手工编辑内容 */
  edited: boolean;
  /** 应用声明的特殊权限（[permissions] 段存在且需确认时返回） */
  permissions?: StoreAppPermissions;
  /** 二进制应用的安装计划（应用类型 binary 时返回；compose 恒为空） */
  binary?: StorePlanBinary;
  /** 原生包应用的安装计划（应用类型 package 时返回；compose 恒为空） */
  package?: StorePlanPackage;
}

/** 二进制应用的安装计划（type = binary 时返回） */
export interface StorePlanBinary {
  /** 下载地址（.tar.gz 归档） */
  url: string;
  /** 解压后可执行文件的相对路径 */
  binary_path: string;
  /** 是否软链接到 /usr/local/bin */
  symlink: boolean;
  /** systemd 单元配置（[Unit] / [Service] 段） */
  unit: string;
  /** 单元落盘绝对路径（/etc/systemd/system 下） */
  unit_file: string;
  /** 解压与应用工作目录（绝对路径） */
  work_dir: string;
}

/** 原生包应用的安装计划（type = package 时返回） */
export interface StorePlanPackage {
  /** 包格式：deb / rpm */
  format: "deb" | "rpm";
  /** 系统包名 */
  name: string;
  /** 包自带的 systemd 单元名（不含 .service） */
  service: string;
  /** 解析后的安装包下载地址 */
  url: string;
  /** 本地落盘文件名 */
  package_file: string;
  /** 本地包管理器：dpkg / rpm */
  manager: string;
  /** 本次安装版本 */
  version: string;
  /** 安装包落盘工作目录 */
  work_dir: string;
}
