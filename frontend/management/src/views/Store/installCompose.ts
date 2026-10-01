/** 安装向导共用的编排文件（yml）工具：首行提示固定、忽略提示后做内容比对 */

/** 说明首行：仅用于提示，不属于编排文件内容 */
export const COMPOSE_NOTICE =
  "# 由 GoPanel 应用商店按第一步参数生成（第 2 步可手工编辑，保存后按编辑后内容安装）";

/** 给生成的编排文件加上首行说明 */
export function withComposeNotice(compose: string) {
  return `${COMPOSE_NOTICE}\n${compose}`;
}

/** 去掉首行说明（说明不属于编排文件内容，比对与提交都先剔除） */
export function stripComposeNotice(text: string) {
  const lines = text.split("\n");
  if (lines[0]?.trim() === COMPOSE_NOTICE) {
    return lines.slice(1).join("\n");
  }
  return text;
}

/** 是否为「按第一步参数生成」的内容（内容一致说明用户未改动） */
export function isComposeUntouched(edited: string, generated: string) {
  const a = stripComposeNotice(edited).trim();
  const b = stripComposeNotice(generated).trim();
  return a === "" || a === b;
}
