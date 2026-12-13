/**
 * 结构化高级配置表单（schema 驱动）：按后端能力清单渲染分组面板与参数控件。
 *
 * 能力清单由 GET /proxy/capabilities 按引擎 + 站点类型下发，不支持的能力
 * 不在清单里（直接隐藏）；参数控件按 Param.type 分发，值写入高级配置表单态。
 */
import {
  Collapse,
  Input,
  InputNumber,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
} from "antd";
import type {
  CapabilityParam,
  EngineCapability,
} from "@/types/manager/network/proxy";
import {
  type AdvancedState,
  capActive,
  SSL_DEPENDENT_CAPS,
} from "./advancedState";
import { RedirectRules, RewriteRules } from "./ProxyAdvancedRules";

/** 分组展示顺序与文案（与后端 Group* 常量对应） */
const GROUPS = [
  { key: "security", label: "安全" },
  { key: "routing", label: "路由与重写" },
  { key: "performance", label: "性能" },
];

/** 字符串数组值（tags 控件） */
function strList(v: unknown): string[] {
  return Array.isArray(v)
    ? v.filter((x): x is string => typeof x === "string")
    : [];
}

/** 单个参数控件（按后端控件类型分发） */
function ParamControl({
  param,
  value,
  onChange,
  engine,
}: {
  param: CapabilityParam;
  value: unknown;
  onChange: (v: unknown) => void;
  engine: string;
}) {
  switch (param.type) {
    case "bool":
      return (
        <Switch
          size="small"
          checked={value === true}
          onChange={(checked) => onChange(checked)}
        />
      );
    case "int":
      return (
        <InputNumber
          min={param.min}
          max={param.max}
          value={typeof value === "number" ? value : undefined}
          onChange={(v) => onChange(v ?? 0)}
          style={{ width: 200 }}
        />
      );
    case "text":
      return (
        <Input
          value={typeof value === "string" ? value : ""}
          onChange={(e) => onChange(e.target.value)}
          placeholder={param.hint || "可选"}
        />
      );
    case "tags":
      return (
        <Select
          mode="tags"
          value={strList(value)}
          onChange={(v) => onChange(v)}
          tokenSeparators={[",", " "]}
          options={(param.options || []).map((o) => ({
            value: o.value,
            label: o.label || o.value,
          }))}
          placeholder="输入后回车，可多个"
          style={{ width: "100%" }}
        />
      );
    case "enum":
      return (
        <Select
          value={typeof value === "string" ? value : undefined}
          onChange={(v) => onChange(v)}
          options={(param.options || []).map((o) => ({
            value: o.value,
            label: o.label || o.value,
          }))}
          style={{ width: 280 }}
        />
      );
    case "rewrite_rules":
      return <RewriteRules value={value} onChange={onChange} engine={engine} />;
    case "redirect_rules":
      return <RedirectRules value={value} onChange={onChange} />;
    default:
      return null;
  }
}

interface ProxyAdvancedFieldsProps {
  capabilities: EngineCapability[]; /** 当前引擎 + 类型下可用的能力（必填） */
  value: AdvancedState; /** 高级配置表单态（必填） */
  onChange: (next: AdvancedState) => void; /** 表单态更新（必填） */
  engine: string; /** 目标引擎（nginx/openresty/caddy，必填） */
  siteType: string; /** 站点类型（决定 SPA 等参数可见性，必填） */
  sslEnabled: boolean; /** SSL 是否启用（依赖 SSL 的能力开关据此禁用，必填） */
}

export default function ProxyAdvancedFields({
  capabilities,
  value,
  onChange,
  engine,
  siteType,
  sslEnabled,
}: ProxyAdvancedFieldsProps) {
  if (capabilities.length === 0) return null;

  const setParam = (capKey: string, paramKey: string, v: unknown) =>
    onChange({
      ...value,
      [capKey]: { ...value[capKey], [paramKey]: v },
    });

  /** 单个能力面板内容 */
  const capBody = (cap: EngineCapability) => {
    const val = value[cap.key] || {};
    const active = capActive(cap.key, val);
    const hasEnabled = cap.params.some((p) => p.key === "enabled");
    const sslBlocked = SSL_DEPENDENT_CAPS.includes(cap.key) && !sslEnabled;
    // 参数可见性：带开关的能力启用后才展开；SPA 仅静态站；套件仅 nginx 系
    const showParams = !hasEnabled || active;
    const params = cap.params.filter((p) => {
      if (p.key === "enabled") return false;
      if (p.key === "spa" && siteType !== "static") return false;
      if (p.key === "ciphers" && engine === "caddy") return false;
      return true;
    });
    return (
      <div>
        <Typography.Paragraph
          type="secondary"
          style={{ fontSize: 12, marginBottom: 12 }}
        >
          {cap.desc}
        </Typography.Paragraph>
        {hasEnabled && (
          <div style={{ marginBottom: 12 }}>
            <Space size={8}>
              <Switch
                size="small"
                checked={val.enabled === true}
                disabled={sslBlocked}
                onChange={(checked) => setParam(cap.key, "enabled", checked)}
              />
              <span>启用</span>
              {sslBlocked && (
                <Typography.Text type="warning" style={{ fontSize: 12 }}>
                  需先启用 SSL
                </Typography.Text>
              )}
            </Space>
          </div>
        )}
        {showParams &&
          params.map((p) => (
            <div key={p.key} style={{ marginBottom: 12 }}>
              <div style={{ marginBottom: 4 }}>
                <Typography.Text>
                  {p.label}
                  {p.required && <span style={{ color: "#ff4d4f" }}> *</span>}
                </Typography.Text>
              </div>
              <ParamControl
                param={p}
                value={val[p.key]}
                onChange={(v) => setParam(cap.key, p.key, v)}
                engine={engine}
              />
              {p.hint && (
                <Typography.Text
                  type="secondary"
                  style={{ fontSize: 12, display: "block", marginTop: 4 }}
                >
                  {p.hint}
                </Typography.Text>
              )}
            </div>
          ))}
      </div>
    );
  };

  return (
    <div style={{ marginBottom: 16 }}>
      {GROUPS.map((g) => {
        const caps = capabilities.filter((c) => c.group === g.key);
        if (caps.length === 0) return null;
        return (
          <div key={g.key} style={{ marginBottom: 12 }}>
            <Typography.Text
              strong
              style={{ display: "block", marginBottom: 8 }}
            >
              {g.label}
            </Typography.Text>
            <Collapse
              size="small"
              items={caps.map((cap) => ({
                key: cap.key,
                label: (
                  <Space size={8}>
                    <span>{cap.label}</span>
                    {capActive(cap.key, value[cap.key] || {}) && (
                      <Tag color="green">已启用</Tag>
                    )}
                  </Space>
                ),
                children: capBody(cap),
              }))}
            />
          </div>
        );
      })}
    </div>
  );
}
