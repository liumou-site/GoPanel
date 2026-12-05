/**
 * 安装向导第 1 步的「端口与防火墙」：
 *  - 行数据以应用 [[ports]] 声明回填（宿主机端口、容器端口、协议、访问类型）；
 *  - Docker 展示宿主机→容器映射；二进制只展示进程监听端口，不展示容器端口；
 *  - 宿主机端口统一在此编辑（port 类型安装参数不再出现在基础参数区）：
 *    声明中 ${VAR} 形式的安装参数引用直接显示参数的当前值（即用户看到的
 *    默认值），编辑时写回同一 form 键 —— 编排模板里该变量的其他引用保持
 *    联动，.env 变量与端口行始终一致；
 *  - 每行一个「同步开放防火墙」开关（参考 1Panel 安装表单的 allowPort），
 *    安装时面板调用系统防火墙放行所选端口（未启用防火墙时自动跳过）。
 */
import { Button, Input, Space, Switch, Tag, Tooltip, Typography } from "antd";
import type { FormInstance } from "antd";
import { DeleteOutlined } from "@ant-design/icons";
import type { StoreOption } from "@/types/store/options";

/** 端口配置行（fromSpec=true 表示来自应用 [[ports]] 声明，协议 / 容器端口只读） */
export interface PortInputRow {
  host: string;
  container: string;
  protocol: string;
  type: string;
  /** 端口作用说明（来自应用 [[ports]] 声明） */
  description: string;
  openFirewall: boolean;
  /** 安装时自动创建上游资产（仅 Web 端口可勾选；与后端节点是两个独立资产） */
  createUpstream: boolean;
  /** 安装时自动创建后端节点资产（仅 Web 端口可勾选） */
  createBackendNode: boolean;
  fromSpec: boolean;
}

interface InstallPortSectionProps {
  rows: PortInputRow[];
  onChange: (rows: PortInputRow[]) => void;
  /** 安装参数表单实例（port 类型参数的值存取） */
  form: FormInstance;
  /** 应用声明的安装参数（解析 ${VAR} 引用与默认值） */
  options: StoreOption[];
  /** 是否 Docker 部署（决定是否展示容器端口与允许删除端口映射） */
  docker: boolean;
  /** 应用声明的端口总数（区分「未声明端口」与「用户已删光」） */
  declaredCount: number;
}

/** 端口协议默认值（空 / 非 udp 一律按 tcp 处理，与后端解析一致） */
export function normalizePortProtocol(protocol: string): string {
  return protocol.toLowerCase() === "udp" ? "udp" : "tcp";
}

/** ${VAR} 占位形式（单变量整段引用，如 ${HTTP_PORT}） */
const VAR_PATTERN = /^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$/;

/** ${VAR} 引用（可能嵌在文本中，如 example.com:${WEB_PORT}） */
const VAR_ANY = /\$\{([A-Za-z_][A-Za-z0-9_]*)\}/g;

export default function InstallPortSection({
  rows,
  onChange,
  form,
  options,
  docker,
  declaredCount,
}: InstallPortSectionProps) {
  const update = (idx: number, patch: Partial<PortInputRow>) => {
    const next = [...rows];
    next[idx] = { ...next[idx], ...patch };
    onChange(next);
  };

  /** 参数键 → 参数定义（默认值兜底用） */
  const optionMap = new Map(options.map((o) => [o.key, o]));

  /** 读取参数当前值（form 优先，缺省回退参数默认值），统一为字符串 */
  const paramValue = (key: string): string => {
    const v = form.getFieldValue(key);
    if (v !== undefined && v !== null && `${v}` !== "") return `${v}`;
    const opt = optionMap.get(key);
    return opt?.default ?? "";
  };

  /** 把行 host 求值为用户可读的实际值（${VAR} → 参数当前值，无法解析保留原文） */
  const displayHost = (host: string): string =>
    host.replace(VAR_ANY, (raw, key) => paramValue(key) || raw);

  /** 编辑宿主机端口：写回参数（单变量占位）或按字面量保存，保持联动 */
  const changeHost = (idx: number, row: PortInputRow, value: string) => {
    const matched = row.host.match(VAR_PATTERN);
    if (matched && optionMap.has(matched[1])) {
      form.setFieldValue(
        matched[1],
        value === "" ? optionMap.get(matched[1])?.default : value,
      );
      update(idx, { host: row.host }); // 占位形式不变，值存于 form
      return;
    }
    update(idx, { host: value });
  };

  return (
    <div style={{ marginTop: 16 }}>
      <div className="store-form-group">端口与防火墙</div>
      <Typography.Text
        type="secondary"
        style={{ display: "block", marginBottom: 8 }}
      >
        宿主机端口默认取应用声明的默认值，可修改；勾选「开放防火墙」后，安装时面板会在系统防火墙放行该端口，未启用防火墙
        / 无权限时自动跳过，不影响安装。Web
        端口可勾选「创建节点与上游」：安装成功后自动创建后端节点资源与同名上游并绑定，反向代理可直接绑定该上游访问应用。
        {docker
          ? "不需要的 Docker 端口映射可逐行删除，删除后不会写入编排文件，也不会放行防火墙。"
          : "二进制应用直接监听宿主机端口，不存在容器端口映射；端口由运行中的服务实际监听。"}
      </Typography.Text>
      {rows.length === 0 ? (
        <Typography.Text
          type="secondary"
          style={{ display: "block", marginBottom: 8 }}
        >
          {docker && declaredCount > 0
            ? "已删除全部端口映射；安装时不会发布任何端口。重新打开安装向导可恢复应用默认端口。"
            : "该应用未声明端口，无需开放防火墙。"}
        </Typography.Text>
      ) : null}
      {rows.map((row, idx) => (
        <div
          key={`${row.fromSpec ? "spec" : "extra"}-${idx}`}
          style={{ marginBottom: 8 }}
        >
          <Space style={{ display: "flex" }} align="center">
            <Tooltip title={docker ? "宿主机端口" : "服务监听端口"}>
              <Input
                style={{ width: 150 }}
                placeholder="例：8080"
                value={displayHost(row.host)}
                onChange={(e) => changeHost(idx, row, e.target.value)}
              />
            </Tooltip>
            {docker ? (
              <Tooltip title="容器内端口（由应用声明，只读）">
                <Input
                  style={{ width: 110 }}
                  value={row.container}
                  readOnly={row.fromSpec}
                  disabled={row.fromSpec}
                />
              </Tooltip>
            ) : null}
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
            {(row.type === "http" || row.type === "https") && (
              <>
                <Tooltip title="安装成功后自动创建上游资产并绑定同端口的后端节点（没有节点时自动补建）">
                  <span style={{ fontSize: 12 }}>
                    创建上游
                    <Switch
                      size="small"
                      style={{ marginLeft: 4 }}
                      checked={row.createUpstream}
                      onChange={(checked) =>
                        update(idx, { createUpstream: checked })
                      }
                    />
                  </span>
                </Tooltip>
                <Tooltip title="安装成功后自动登记后端节点 127.0.0.1:宿主机端口，节点是全局资产，可被多个上游复用">
                  <span style={{ fontSize: 12 }}>
                    创建后端节点
                    <Switch
                      size="small"
                      style={{ marginLeft: 4 }}
                      checked={row.createBackendNode}
                      onChange={(checked) =>
                        update(idx, { createBackendNode: checked })
                      }
                    />
                  </span>
                </Tooltip>
              </>
            )}
            {docker ? (
              <Tooltip title="删除该端口映射：安装时不会写入编排文件，也不会放行防火墙">
                <Button
                  type="text"
                  danger
                  size="small"
                  icon={<DeleteOutlined />}
                  aria-label={`删除 ${row.container}/${normalizePortProtocol(row.protocol)} 端口映射`}
                  onClick={() =>
                    onChange(rows.filter((_, index) => index !== idx))
                  }
                />
              </Tooltip>
            ) : null}
          </Space>
          <Typography.Text
            type="secondary"
            style={{
              display: "block",
              marginTop: 2,
              marginLeft: 4,
              fontSize: 12,
            }}
          >
            作用：{row.description || "未声明"}
          </Typography.Text>
        </div>
      ))}
    </div>
  );
}
