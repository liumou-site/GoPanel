/**
 * 大小写与首尾空白无关的字符串相等比较。
 *
 * 与后端 `strings.EqualFold(strings.TrimSpace(a), b)` 的口径对齐：外部来源
 * 的状态字符串（online / ONLINE / " online "）都按同一归一结果比对，避免
 * 大小写或空格导致的误判。null / undefined 视为空串。
 */
export function equalsCI(a: string | undefined | null, b: string): boolean {
  return (
    String(a ?? "")
      .trim()
      .toLowerCase() === b.trim().toLowerCase()
  );
}
