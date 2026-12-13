/** 网站详情：结构化高级配置摘要（按能力清单渲染标签与参数，含专家片段） */
import { useEffect, useMemo, useState } from "react";
import { Descriptions } from "antd";
import { getProxyCapabilities } from "@/api/proxy";
import type {
  EngineCapability,
  ProxyItem,
} from "@/types/manager/network/proxy";
import { capActive, parseAdvanced } from "./advancedState";

/** 参数值简写（规则行 → 来源 → 目标；数组逗号拼接；布尔是/否） */
function formatVal(v: unknown): string {
  if (Array.isArray(v)) return v.map(formatVal).join(", ");
  if (v && typeof v === "object") {
    const o = v as Record<string, unknown>;
    if ("pattern" in o || "from" in o) {
      const from = o.pattern ?? o.from ?? "";
      const to = o.target ?? o.to ?? "";
      const extra = o.flag
        ? ` [${o.flag}]`
        : o.code
          ? ` (${o.code}${o.keep_uri ? ", 保留URI" : ""})`
          : "";
      return `${from} → ${to}${extra}`;
    }
    return JSON.stringify(v);
  }
  if (typeof v === "boolean") return v ? "是" : "否";
  return String(v);
}

/** 单能力摘要：启用状态 + 各参数（跳过空值） */
function summarize(
  cap: EngineCapability | undefined,
  v: Record<string, unknown>,
): string {
  if (!cap) return JSON.stringify(v);
  const parts: string[] = [];
  for (const p of cap.params) {
    const val = v[p.key];
    if (val === undefined || val === null || val === "") continue;
    if (p.key === "enabled") {
      parts.unshift(val === true ? "已启用" : "已停用");
      continue;
    }
    if (Array.isArray(val) && val.length === 0) continue;
    parts.push(`${p.label}: ${formatVal(val)}`);
  }
  return parts.join("；") || "已配置";
}

export default function ProxyAdvancedSummary({ proxy }: { proxy: ProxyItem }) {
  const state = useMemo(
    () => parseAdvanced(proxy.advanced_config),
    [proxy.advanced_config],
  );
  const activeKeys = Object.keys(state).filter((k) => capActive(k, state[k]));
  const [caps, setCaps] = useState<EngineCapability[]>([]);

  useEffect(() => {
    if (!activeKeys.length) return;
    let cancelled = false;
    getProxyCapabilities(proxy.deploy_target || "", proxy.type)
      .then((r) => {
        if (!cancelled) setCaps(r.capabilities);
      })
      .catch(() => {
        if (!cancelled) setCaps([]);
      });
    return () => {
      cancelled = true;
    };
  }, [proxy.deploy_target, proxy.type, activeKeys.length]);

  if (!activeKeys.length && !proxy.extra_config) return null;

  return (
    <>
      {activeKeys.length > 0 && (
        <>
          <div style={{ marginTop: 16, fontWeight: 500, marginBottom: 8 }}>
            高级配置
          </div>
          <Descriptions column={1} bordered size="small">
            {activeKeys.map((k) => {
              const cap = caps.find((c) => c.key === k);
              return (
                <Descriptions.Item key={k} label={cap?.label || k}>
                  {summarize(cap, state[k])}
                </Descriptions.Item>
              );
            })}
          </Descriptions>
        </>
      )}
      {proxy.extra_config && (
        <>
          <div style={{ marginTop: 16, fontWeight: 500, marginBottom: 8 }}>
            专家配置片段
          </div>
          <pre
            className="ssh-mono"
            style={{
              margin: 0,
              padding: 12,
              maxHeight: 200,
              overflow: "auto",
              background: "rgba(127, 127, 127, 0.12)",
              border: "1px solid rgba(128, 128, 128, 0.25)",
              borderRadius: 8,
              fontSize: 12,
              whiteSpace: "pre",
            }}
          >
            {proxy.extra_config}
          </pre>
        </>
      )}
    </>
  );
}
