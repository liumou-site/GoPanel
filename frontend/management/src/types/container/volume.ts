/** Docker 卷管理类型：创建 / 删除 */

/** 创建卷入参 */
export interface DockerVolumeCreateInput {
  /** 卷名（必填，唯一） */
  name: string;
  /** 驱动（默认 local） */
  driver?: string;
  /** 驱动选项（KEY=VALUE） */
  options?: { key: string; value: string }[];
  /** 标签（KEY=VALUE） */
  labels?: { key: string; value: string }[];
  /** 目标引擎端点；留空为默认引擎 */
  endpoint?: string;
}

/** 创建卷结果 */
export interface DockerVolumeCreateResult {
  /** 卷名 */
  name: string;
  /** 实际使用的驱动 */
  driver: string;
  /** 宿主机挂载点 */
  mountpoint: string;
}
