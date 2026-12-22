/** 创建编排弹窗的变量配置区：展示自动提取的变量并允许编辑/手动补充 */
import { Button, Input, Tag } from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import type { ComposeVarRow } from "./composeVariables";

interface ComposeVariablesFieldProps {
  /** 当前变量行（提取变量 + 手动变量） */
  rows: ComposeVarRow[];
  /** 变量行变化回调 */
  onChange: (rows: ComposeVarRow[]) => void;
}

export default function ComposeVariablesField({
  rows,
  onChange,
}: ComposeVariablesFieldProps) {
  const extractedCount = rows.filter((r) => r.extracted).length;

  const update = (index: number, patch: Partial<ComposeVarRow>) => {
    onChange(rows.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  };

  const remove = (index: number) => {
    onChange(rows.filter((_, i) => i !== index));
  };

  const add = () => {
    onChange([
      ...rows,
      {
        name: "",
        value: "",
        defaultValue: "",
        required: false,
        extracted: false,
      },
    ]);
  };

  return (
    <div
      style={{
        marginTop: -4,
        marginBottom: 12,
        padding: "10px 12px",
        borderRadius: 6,
        border: "1px solid var(--border)",
        background: "rgba(0,165,239,0.04)",
      }}
    >
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 8,
          marginBottom: 6,
        }}
      >
        <span style={{ fontSize: 13, fontWeight: 600 }}>
          变量配置（.env）
          {rows.length > 0 ? ` · ${rows.length} 项` : ""}
        </span>
        {extractedCount > 0 && (
          <span style={{ fontSize: 12, color: "var(--text-2)" }}>
            已自动提取 {extractedCount} 个变量
          </span>
        )}
        <span style={{ flex: 1 }} />
        <Button size="small" icon={<PlusOutlined />} onClick={add}>
          添加变量
        </Button>
      </div>
      <div
        style={{
          marginBottom: rows.length > 0 ? 8 : 0,
          color: "var(--text-2)",
          fontSize: 12,
          lineHeight: 1.6,
        }}
      >
        自动识别编排内容中的 {"${VAR}"} / {"${VAR:-默认值}"} 写法；
        创建时写入项目目录 .env（与 docker-compose.yml 同目录），并生成脱敏模板
        .env.example。
      </div>
      {rows.length === 0 ? (
        <div style={{ color: "var(--text-2)", fontSize: 12 }}>
          编排内容中未检测到变量，可点击「添加变量」手动补充。
        </div>
      ) : (
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            gap: 6,
            maxHeight: 220,
            overflowY: "auto",
            paddingRight: 4,
          }}
        >
          {rows.map((row, index) => (
            <div
              key={`${row.extracted ? "e" : "m"}-${row.name || "new"}-${index}`}
              style={{
                display: "grid",
                gridTemplateColumns: "minmax(180px, 240px) 1fr auto",
                gap: 8,
                alignItems: "center",
              }}
            >
              {row.extracted ? (
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 6,
                    minWidth: 0,
                  }}
                >
                  <span
                    className="pm-mono"
                    title={row.name}
                    style={{
                      fontSize: 12,
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {row.name}
                  </span>
                  <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                    自动
                  </Tag>
                  {row.required && (
                    <Tag color="orange" style={{ marginInlineEnd: 0 }}>
                      必填
                    </Tag>
                  )}
                </div>
              ) : (
                <Input
                  size="small"
                  placeholder="变量名，如 APP_PORT"
                  value={row.name}
                  onChange={(e) => update(index, { name: e.target.value })}
                />
              )}
              <Input
                size="small"
                placeholder={row.defaultValue ? "变量值" : "变量值（可留空）"}
                value={row.value}
                onChange={(e) => update(index, { value: e.target.value })}
              />
              {row.extracted ? (
                <span />
              ) : (
                <Button
                  size="small"
                  type="text"
                  danger
                  icon={<DeleteOutlined />}
                  aria-label="删除变量"
                  onClick={() => remove(index)}
                />
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
