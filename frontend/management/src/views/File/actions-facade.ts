/** 文件操作门面：统一从 actions.ts 导出，供页面与组件按需引用 */
export { fileActions as default, fileActions } from "./actions";
export { reportBatch } from "./actions";

export type { FileEntry } from "@/types/file";
