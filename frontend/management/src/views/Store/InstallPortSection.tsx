/**
 * 安装向导第 1 步的「端口与防火墙」：
 *  - 行数据以应用 [[ports]] 声明回填（宿主机端口、容器端口、协议、访问类型）；
 *  - 宿主机端口可编辑，支持 ${VAR} 安装参数占位（如 ${HTTP_PORT}），后端按
 *    .env 变量表求值后放行；协议 / 容器端口由应用声明只读展示；
 *  - 每行一个「同步开放防火墙」开关（参考 1Panel 安装表单的 allowPort），
 *    安装时面板调用系统防火墙放行所选端口（未启用防火墙时自动跳过）。
 */
import { Input, Space, Switch, Tag, Tooltip, Typography } from "antd";

/** 端口配置行（fromSpec=true 表示来自应用 [[ports]] 声明，协议 / 容器端口只读） */
export interface PortInputRow {
  host: string;
  container: string;
  protocol: string;
  type: string;
  openFirewall: boolean;
  fromSpec: boolean;
}

interface InstallPortSectionProps {
  rows: PortInputRow[];
  onChange: (rows: PortInputRow[]) => void;
}

/** 端口协议默认值（空 / 非 udp 一律按 tcp 处理，与后端解析一致） */
export function normalizePortProtocol(protocol: string): string {
  return protocol.toLowerCase() === "udp" ? "udp" : "tcp";
}

export default function InstallPortSection({
  rows,
  onChange,
}: InstallPortSectionProps) {
  const update = (idx: number, patch: Partial<PortInputRow>) => {
    const next = [...rows];
    next[idx] = { ...next[idx], ...patch };
    onChange(next);
  };

  return (
    <div style={{ marginTop: 16 }}>
      <div className="store-form-group">端口与防火墙</div>
      <Typography.Text
        type="secondary"
        style={{ display: "block", marginBottom: 8 }}
      >
        宿主机端口默认取应用声明，可修改；支持 <code>{"${HTTP_PORT}"}</code>
        形式的安装参数占位（按实际填入的变量值放行）。勾选「开放防火墙」后，安装
        时面板会在系统防火墙放行该端口（参考 1Panel）；未启用防火墙 /
        无权限时自动 跳过，不影响安装。
      </Typography.Text>
      {rows.length === 0 ? (
        <Typography.Text
          type="secondary"
          style={{ display: "block", marginBottom: 8 }}
        >
          该应用未声明端口，无需开放防火墙。
        </Typography.Text>
      ) : null}
      {rows.map((row, idx) => (
        <Space
          key={`${row.fromSpec ? "spec" : "extra"}-${idx}`}
          style={{ display: "flex", marginBottom: 4 }}
          align="center"
        >
          <Tooltip title="宿主机端口（支持 ${VAR} 安装参数，如 ${HTTP_PORT}）">
            <Input
              style={{ width: 150 }}
              placeholder="例：8080 或 ${HTTP_PORT}"
              value={row.host}
              onChange={(e) => update(idx, { host: e.target.value })}
            />
          </Tooltip>
          <Tooltip title="容器内端口（由应用声明，只读）">
            <Input
              style={{ width: 110 }}
              value={row.container}
              readOnly={row.fromSpec}
              disabled={row.fromSpec}
            />
          </Tooltip>
          <Tag color={row.protocol === "udp" ? "purple" : "blue"}>
            {normalizePortProtocol(row.protocol)}
          </Tag>
          {row.type === "http" || row.type === "https" ? (
            <Tag color="green">{row.type === "https" ? "HTTPS" : "HTTP"}</Tag>
          ) : null}
          <span style={{ fontSize: 12 }}>
            开放防火墙
            <Switch
              size="small"
              style={{ marginLeft: 4 }}
              checked={row.openFirewall}
              onChange={(checked) => update(idx, { openFirewall: checked })}
            />
          </span>
        </Space>
      ))}
    </div>
  );
}
