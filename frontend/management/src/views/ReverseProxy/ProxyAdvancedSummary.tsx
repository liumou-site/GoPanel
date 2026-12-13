/** 网站详情：结构化高级配置摘要（按能力清单渲染标签与参数，含专家片段） */
import { useEffect, useMemo, useState } from "react";
import { Descriptions, Tag, Typography } from "antd";
import { getProxyCapabilities } from "@/api/proxy";
import type {
  EngineCapability,
  ProxyItem,
} from "@/types/manager/network/proxy";
import { capActive, parseAdvanced } from "./advancedState";
import { parseDeployTarget, serverMeta } from "./ServerMeta";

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
  const target = parseDeployTarget(proxy.deploy_target || "");
  const engineLabel = serverMeta[target.kind]?.label || target.kind;
  const [caps, setCaps] = useState<EngineCapability[]>([]);

  // 能力清单必须按站点实际部署引擎解析：空目标不能交给后端按历史默认
  // caddy 处理，否则 OpenResty 站点会显示 Caddy 专属高级项。
  useEffect(() => {
    setCaps([]);
    if (!target.kind || !activeKeys.length) return;
    let cancelled = false;
    getProxyCapabilities(proxy.deploy_target || "", proxy.type)
      .then((r) => {
        if (cancelled) return;
        // 后端已过滤，前端再按引擎 / 站点类型兜底，避免旧目标或空响应串味。
        setCaps(
          r.capabilities.filter(
            (c) =>
              (c.engines || []).includes(target.kind) &&
              (c.site_types || []).includes(proxy.type),
          ),
        );
      })
      .catch(() => {
        if (!cancelled) setCaps([]);
      });
    return () => {
      cancelled = true;
    };
  }, [proxy.deploy_target, proxy.type, target.kind, activeKeys.length]);

  if (!activeKeys.length && !proxy.extra_config) return null;

  const visibleKeys = caps.length
    ? activeKeys.filter((k) => caps.some((c) => c.key === k))
    : activeKeys;
  const unsupportedKeys = caps.length
    ? activeKeys.filter((k) => !caps.some((c) => c.key === k))
    : [];

  return (
    <>
      {(visibleKeys.length > 0 || unsupportedKeys.length > 0) && (
        <>
          <div style={{ marginTop: 16, fontWeight: 500, marginBottom: 8 }}>
            高级配置
            {target.kind ? (
              <Tag
                color={serverMeta[target.kind]?.color || "default"}
                style={{ marginLeft: 8 }}
              >
                {engineLabel}
              </Tag>
            ) : (
              <Tag style={{ marginLeft: 8 }}>部署目标未记录</Tag>
            )}
          </div>
          {unsupportedKeys.length > 0 && (
            <Typography.Text
              type="warning"
              style={{ display: "block", marginBottom: 8, fontSize: 12 }}
            >
              以下配置当前引擎不支持，已忽略：{unsupportedKeys.join("、")}
            </Typography.Text>
          )}
          {visibleKeys.length > 0 && (
            <Descriptions column={1} bordered size="small">
              {visibleKeys.map((k) => {
                const cap = caps.find((c) => c.key === k);
                return (
                  <Descriptions.Item key={k} label={cap?.label || k}>
                    {summarize(cap, state[k])}
                  </Descriptions.Item>
                );
              })}
            </Descriptions>
          )}
        </>
      )}
      {proxy.extra_config && (
        <>
          <div style={{ marginTop: 16, fontWeight: 500, marginBottom: 8 }}>
            专家配置片段
            {target.kind ? (
              <Tag
                color={serverMeta[target.kind]?.color || "default"}
                style={{ marginLeft: 8 }}
              >
                按 {engineLabel} 语法
              </Tag>
            ) : null}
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
