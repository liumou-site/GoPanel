/**
 * 结构化高级配置的表单态工具（对应后端 webengine.Advanced JSON）。
 *
 * 表单态 = 能力键 → 参数对象；与后端「能力缺席 = 未配置」口径对齐：
 * 序列化时只保留生效能力，未启用 / 空规则的能力不下发。
 */
import type { EngineCapability } from "@/types/manager/network/proxy";

/** 表单态：能力键 → 参数对象（字段名与后端 Advanced JSON 一致） */
export type AdvancedState = Record<string, Record<string, unknown>>;

/** 依赖 SSL 的能力（SSL 关闭时自动停用，与后端校验口径一致） */
export const SSL_DEPENDENT_CAPS = ["https_redirect", "hsts", "tls_options"];

/** 解析 advanced_config JSON（空串 / 非法 JSON 返回空态，不阻断表单） */
export function parseAdvanced(raw?: string): AdvancedState {
  if (!raw) return {};
  try {
    const obj: unknown = JSON.parse(raw);
    if (!obj || typeof obj !== "object" || Array.isArray(obj)) return {};
    const out: AdvancedState = {};
    for (const [k, v] of Object.entries(obj)) {
      if (v && typeof v === "object" && !Array.isArray(v)) {
        out[k] = v as Record<string, unknown>;
      }
    }
    return out;
  } catch {
    return {};
  }
}

/** 列表长度（非数组按 0） */
function countList(v: unknown): number {
  return Array.isArray(v) ? v.length : 0;
}

/** 能力是否生效（与后端 *Active 同口径：enabled 开关 / SPA / 非空规则或名单） */
export function capActive(
  key: string,
  value: Record<string, unknown>,
): boolean {
  if ("enabled" in value) return value.enabled === true;
  if (key === "rewrite")
    return value.spa === true || countList(value.rules) > 0;
  if (key === "ip_acl") return countList(value.list) > 0;
  return countList(value.rules) > 0;
}

/** 合并能力默认值与既有值：保留已填参数，新能力补默认，不支持的能力剔除 */
export function mergeAdvanced(
  prev: AdvancedState,
  caps: EngineCapability[],
): AdvancedState {
  const next: AdvancedState = {};
  for (const cap of caps) {
    const old = prev[cap.key] || {};
    const val: Record<string, unknown> = {};
    for (const p of cap.params) {
      val[p.key] = old[p.key] !== undefined ? old[p.key] : p.default;
    }
    next[cap.key] = val;
  }
  return next;
}

/** 切换到新能力清单后会被清除的生效能力键（引擎 / 类型切换确认提示用） */
export function droppedActiveCaps(
  prev: AdvancedState,
  caps: EngineCapability[],
): string[] {
  const supported = new Set(caps.map((c) => c.key));
  return Object.entries(prev)
    .filter(([k, v]) => !supported.has(k) && capActive(k, v))
    .map(([k]) => k);
}

/** 清理规则表中的全空行（用户点了「添加」但没填的行不下发） */
function cleanRules(v: unknown): unknown[] {
  if (!Array.isArray(v)) return [];
  return v.filter(
    (r) =>
      r &&
      typeof r === "object" &&
      Object.values(r).some((x) => typeof x === "string" && x.trim() !== ""),
  );
}

/** 序列化为 advanced_config JSON（只保留生效能力；空配置返回空串） */
export function serializeAdvanced(
  state: AdvancedState,
  caps: EngineCapability[],
): string {
  const supported = new Set(caps.map((c) => c.key));
  const out: AdvancedState = {};
  for (const [k, v] of Object.entries(state)) {
    if (!supported.has(k)) continue;
    const val = { ...v };
    if (k === "rewrite" || k === "redirects") val.rules = cleanRules(v.rules);
    if (capActive(k, val)) out[k] = val;
  }
  return Object.keys(out).length ? JSON.stringify(out) : "";
}
