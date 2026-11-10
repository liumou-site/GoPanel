/** Docker 弹窗里的 KEY=VALUE 文本互转（网络 / 卷的创建与更新共用一套口径） */

/** 每行一条 K=V 文本 → 键值对列表（忽略空行；无 `=` 时视为只有 Key） */
export function parseKVText(
  text: string | undefined,
): { key: string; value: string }[] {
  return (text ?? "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const i = line.indexOf("=");
      return i < 0
        ? { key: line, value: "" }
        : { key: line.slice(0, i).trim(), value: line.slice(i + 1).trim() };
    });
}

/** 详情里的 KEY=VALUE 列表 → 每行一条的文本（供表单预填） */
export function kvTextOf(list: string[] | undefined): string {
  return (list ?? []).join("\n");
}
