/**
 * 高级能力的规则表控件：重写规则（rewrite_rules）与重定向规则（redirect_rules）。
 * 受控组件（值来自高级配置表单态），行内编辑 + 增删；空行由序列化时清理。
 */
import { Button, Input, Select, Space, Switch } from "antd";
import { MinusCircleOutlined, PlusOutlined } from "@ant-design/icons";

/** 一条重写规则（与后端 webengine.RewriteRule 字段一致） */
export interface RewriteRuleRow {
  pattern: string;
  target: string;
  flag: string;
}

/** 一条重定向规则（与后端 webengine.RedirectRule 字段一致） */
export interface RedirectRuleRow {
  from: string;
  to: string;
  code: number;
  keep_uri: boolean;
}

/** 把未知值规整为规则行数组 */
function rowsOf<T>(value: unknown): T[] {
  return Array.isArray(value) ? (value as T[]) : [];
}

const FLAG_OPTIONS = [
  { value: "last", label: "last" },
  { value: "break", label: "break" },
  { value: "redirect", label: "redirect（302）" },
  { value: "permanent", label: "permanent（301）" },
];

/** 重写规则表：nginx 系为正则 rewrite（带 flag）；Caddy 仅精确路径内部重写 */
export function RewriteRules({
  value,
  onChange,
  engine,
}: {
  value: unknown;
  onChange: (rows: RewriteRuleRow[]) => void;
  engine: string;
}) {
  const rows = rowsOf<RewriteRuleRow>(value);
  const isNginx = engine !== "caddy";
  const patch = (i: number, p: Partial<RewriteRuleRow>) =>
    onChange(rows.map((r, idx) => (idx === i ? { ...r, ...p } : r)));
  return (
    <div>
      {rows.map((r, i) => (
        <Space
          key={i}
          align="baseline"
          style={{ display: "flex", marginBottom: 4 }}
        >
          <Input
            placeholder={
              isNginx ? "正则，如 ^/old/(.*)$" : "精确路径，如 /old.html"
            }
            value={r.pattern || ""}
            onChange={(e) => patch(i, { pattern: e.target.value })}
            style={{ width: 220 }}
          />
          <Input
            placeholder={
              isNginx ? "目标，如 /new/$1" : "目标路径，如 /new.html"
            }
            value={r.target || ""}
            onChange={(e) => patch(i, { target: e.target.value })}
            style={{ width: 200 }}
          />
          {isNginx && (
            <Select
              value={r.flag || "last"}
              options={FLAG_OPTIONS}
              onChange={(flag) => patch(i, { flag })}
              style={{ width: 150 }}
            />
          )}
          <MinusCircleOutlined
            onClick={() => onChange(rows.filter((_, idx) => idx !== i))}
          />
        </Space>
      ))}
      <Button
        size="small"
        icon={<PlusOutlined />}
        onClick={() =>
          onChange([
            ...rows,
            { pattern: "", target: "", flag: isNginx ? "last" : "" },
          ])
        }
      >
        添加规则
      </Button>
    </div>
  );
}

/** 重定向规则表：来源路径前缀 → 目标（301/302，可保留原始 URI） */
export function RedirectRules({
  value,
  onChange,
}: {
  value: unknown;
  onChange: (rows: RedirectRuleRow[]) => void;
}) {
  const rows = rowsOf<RedirectRuleRow>(value);
  const patch = (i: number, p: Partial<RedirectRuleRow>) =>
    onChange(rows.map((r, idx) => (idx === i ? { ...r, ...p } : r)));
  return (
    <div>
      {rows.map((r, i) => (
        <Space
          key={i}
          align="baseline"
          wrap
          style={{ display: "flex", marginBottom: 4 }}
        >
          <Input
            placeholder="来源路径，如 /old"
            value={r.from || ""}
            onChange={(e) => patch(i, { from: e.target.value })}
            style={{ width: 150 }}
          />
          <Input
            placeholder="目标，如 https://new.com 或 /new"
            value={r.to || ""}
            onChange={(e) => patch(i, { to: e.target.value })}
            style={{ width: 220 }}
          />
          <Select
            value={r.code || 301}
            options={[
              { value: 301, label: "301 永久" },
              { value: 302, label: "302 临时" },
            ]}
            onChange={(code) => patch(i, { code })}
            style={{ width: 110 }}
          />
          <Space size={4}>
            <Switch
              size="small"
              checked={r.keep_uri === true}
              onChange={(keep_uri) => patch(i, { keep_uri })}
            />
            <span>保留原始 URI</span>
          </Space>
          <MinusCircleOutlined
            onClick={() => onChange(rows.filter((_, idx) => idx !== i))}
          />
        </Space>
      ))}
      <Button
        size="small"
        icon={<PlusOutlined />}
        onClick={() =>
          onChange([...rows, { from: "", to: "", code: 301, keep_uri: false }])
        }
      >
        添加规则
      </Button>
    </div>
  );
}
