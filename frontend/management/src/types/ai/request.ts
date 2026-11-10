/** AI 助手 · 请求入参类型（描述解包后的请求体） */

/** 服务商：两家官方 + 自定义中转地址 */
export type AiProvider = "deepseek" | "xiaomi" | "custom";

/** 上下文来源：面板概览 / 受限文件 / 终端输出 / 用户粘贴 / 当前页面 */
export type AiContextKind = "panel" | "file" | "terminal" | "paste" | "page";

/** 新增/编辑一组服务配置；api_key 留空表示沿用已保存密钥 */
export interface AiSaveConfigRequest {
  id?: string;
  name?: string;
  provider: AiProvider;
  base_url?: string;
  model: string;
  api_key?: string;
}

/** 弹窗草稿：模型清单拉取与测试连接共用；api_key 留空沿用已存密钥 */
export interface AiDraft {
  config_id?: string;
  provider: AiProvider;
  base_url?: string;
  model?: string;
  api_key?: string;
}

/** 对话消息 */
export interface AiChatMessage {
  role: "user" | "assistant";
  content: string;
}

/** 用户手动附加的分析上下文 */
export interface AiContextItem {
  kind: AiContextKind;
  label: string;
  content: string;
}

/** 流式对话请求 */
export interface AiChatRequest {
  config_id?: string;
  messages: AiChatMessage[];
  contexts?: AiContextItem[];
  /** 是否由后端自动附带面板只读概览（资源统计、异常明细、站点清单），默认开启 */
  auto_context?: boolean;
}

/** 受控读取日志/配置文件 */
export interface AiFileContextRequest {
  path: string;
  lines?: number;
}

/** 已审批命令的执行请求 */
export interface AiExecuteCommandRequest {
  approval_id: string;
  cmd: string;
  cwd: string;
  timeout?: number;
}
