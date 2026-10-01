/**
 * 安装进度（GET /api/progress 的 data 段）。
 *
 * 字段为大写驼峰（与后端 progressResponse 对齐，见 docs/swagger.json）。
 * 新后端安装为即时完成，恒返回 {TotalSize:1, Finished:1, Summary:"安装完成"}，
 * 前端据此立即结束轮询。
 */
export interface SetupProgress {
  /** 安装总步骤数 */
  TotalSize: number;
  /** 已完成步骤数 */
  Finished: number;
  /** 进度说明文案 */
  Summary: string;
  /** 服务端响应时间（可选，当前后端不下发） */
  Timestamp?: number;
}
