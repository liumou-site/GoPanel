/**
 * 安装向导「自定义环境变量」区块：写入 .env 并注入容器。
 * 行数据与开关由向导页持有，本组件只负责展示与回调。
 */
import { Button, Checkbox, Input, Space } from "antd";
import { DeleteOutlined } from "@ant-design/icons";

export interface ExtraEnvRow {
  name: string;
  value: string;
}

interface ExtraEnvSectionProps {
  enabled: boolean;
  onEnabledChange: (enabled: boolean) => void;
  rows: ExtraEnvRow[];
  onRowsChange: (rows: ExtraEnvRow[]) => void;
}

export default function ExtraEnvSection({
  enabled,
  onEnabledChange,
  rows,
  onRowsChange,
}: ExtraEnvSectionProps) {
  return (
    <>
      <div className="store-form-group">自定义环境变量</div>
      <Checkbox
        checked={enabled}
        onChange={(e) => onEnabledChange(e.target.checked)}
      >
        <span style={{ fontSize: 12 }}>
          添加自定义环境变量（写入 .env 并注入容器，如
          <code>TZ</code>、<code>JVM_OPTS</code> 等应用未声明的变量）
        </span>
      </Checkbox>
      {enabled && (
        <div style={{ margin: "8px 0 4px" }}>
          {rows.map((row, idx) => (
            <Space
              key={idx}
              style={{ display: "flex", marginBottom: 4 }}
              align="baseline"
            >
              <Input
                style={{ width: 200 }}
                placeholder="变量名，如 TZ"
                value={row.name}
                onChange={(e) => {
                  const next = [...rows];
                  next[idx] = { ...next[idx], name: e.target.value };
                  onRowsChange(next);
                }}
              />
              <Input
                style={{ width: 280 }}
                placeholder="变量值"
                value={row.value}
                onChange={(e) => {
                  const next = [...rows];
                  next[idx] = { ...next[idx], value: e.target.value };
                  onRowsChange(next);
                }}
              />
              <Button
                size="small"
                type="text"
                danger
                icon={<DeleteOutlined />}
                onClick={() => onRowsChange(rows.filter((_, i) => i !== idx))}
              />
            </Space>
          ))}
          <Button
            size="small"
            onClick={() => onRowsChange([...rows, { name: "", value: "" }])}
          >
            添加变量
          </Button>
        </div>
      )}
    </>
  );
}
