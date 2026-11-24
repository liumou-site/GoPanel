/** 网站服务状态卡片（自 ReverseProxy/index.tsx 拆分） */
import { Alert, Card, Select, Space, Tag, Tooltip, Typography } from "antd";
import { SettingOutlined } from "@ant-design/icons";
import type {
  ProxyServerStatusResult,
  ProxyServiceItem,
  WebServerTarget,
} from "@/types/manager/network/proxy";
import { serverMeta, serverOrder } from "./ServerMeta";
import ServerTargetHints from "./ServerTargetHints";

/** 服务形态标注：容器带容器名，宿主机标注，未安装为空 */
function formLabel(s?: ProxyServiceItem): string {
  if (!s?.installed) return "";
  if (s.run_mode === "docker")
    return s.container ? `容器 ${s.container}` : "容器";
  if (s.run_mode === "native") return "宿主机";
  return "";
}

/** 服务运行状态 → 字体颜色与文案（运行中绿 / 已安装橙 / 未安装灰）。
 *  容器形态在文案里点明容器名，用户能直接对应到 Docker 里的实例。 */
function serviceStateMeta(s?: ProxyServiceItem): {
  type: "success" | "warning" | "secondary";
  label: string;
  tip?: string;
} {
  if (!s?.installed) return { type: "secondary", label: "未安装" };
  const form = formLabel(s);
  const suffix = form ? `（${form}）` : "";
  const tip = s.image ? `镜像：${s.image}` : undefined;
  return s.running
    ? { type: "success", label: `运行中${suffix}`, tip }
    : { type: "warning", label: `已安装未运行${suffix}`, tip };
}

interface Props {
  status: ProxyServerStatusResult | null; /** 网站服务状态数据（必填） */
  settingDefault: boolean; /** 正在设置默认服务状态（必填） */
  onSetDefault: (server: string) => void; /** 设置默认服务回调（必填） */
  targets?: WebServerTarget[]; /** 可落盘目标（宿主机/容器），空数组或未传时不展示提示 */
}

export default function ServerStatusCard({
  status,
  settingDefault,
  onSetDefault,
  targets = [],
}: Props) {
  const svc = status?.services;
  const defaultServer = status?.default || "";

  if (!svc) return null;
  const runningServers = serverOrder.filter((name) => svc[name]?.running);
  const bothRunning = runningServers.length >= 2;
  const noneRunning = runningServers.length === 0;
  const idleServers = serverOrder
    .filter((name) => svc[name]?.installed && !svc[name]?.running)
    .map((name) => serverMeta[name].label);
  const anyInstalled = idleServers.length > 0 || runningServers.length > 0;
  /** 默认服务下拉：未运行的服务不可选（后端只在「已安装且运行中」时采信自定义值） */
  const defaultOptions: { value: string; label: string; disabled: boolean }[] =
    [
      ...serverOrder.map((name) => ({
        value: name as string,
        label: `${serverMeta[name].label}${svc[name]?.running ? "" : "（未运行）"}`,
        disabled: !svc[name]?.running,
      })),
      { value: "", label: "自动检测", disabled: false },
    ];

  return (
    <Card style={{ marginBottom: 16 }} size="small">
      <Space size={16} wrap>
        <span style={{ opacity: 0.75 }}>当前服务：</span>
        {defaultServer ? (
          <Tag color={serverMeta[defaultServer]?.color || "blue"}>
            {serverMeta[defaultServer]?.label || defaultServer}
            {status?.auto ? "（自动检测）" : ""}
          </Tag>
        ) : (
          <Tag color="orange">未设置</Tag>
        )}
        {serverOrder.map((name) => {
          const st = serviceStateMeta(svc[name]);
          return (
            <span key={name}>
              <span style={{ opacity: 0.75 }}>{serverMeta[name].label}：</span>
              {st.tip ? (
                <Tooltip title={st.tip}>
                  <Typography.Text type={st.type}>{st.label}</Typography.Text>
                </Tooltip>
              ) : (
                <Typography.Text type={st.type}>{st.label}</Typography.Text>
              )}
            </span>
          );
        })}
        <span style={{ display: "inline-flex", alignItems: "center" }}>
          <SettingOutlined style={{ marginRight: 6, opacity: 0.6 }} />
          <Select
            size="small"
            style={{ width: 160 }}
            value={defaultServer || undefined}
            placeholder={bothRunning ? "选择默认服务" : "自动检测"}
            loading={settingDefault}
            onChange={onSetDefault}
            options={defaultOptions}
          />
        </span>
      </Space>
      {bothRunning && !defaultServer && (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: 12 }}
          title="检测到多个网站服务均已安装并运行，请在右侧设置中选择默认服务"
        />
      )}
      {noneRunning && (
        <Alert
          type={anyInstalled ? "warning" : "info"}
          showIcon
          style={{ marginTop: 12 }}
          title={
            anyInstalled
              ? `检测到网站服务已安装但未运行（${idleServers.join("、")}），站点配置落盘前请先启动服务`
              : "未检测到运行中的网站服务（NGINX / OpenResty / Caddy），配置预览与导出仍可使用"
          }
          description={
            anyInstalled
              ? "宿主机安装的服务到「系统管理 → 服务管理」启动；容器形态到「Docker 管理」启动对应容器"
              : "可到「应用商店」安装 OpenResty / NGINX / Caddy，或在「Docker 管理」用编排启动容器"
          }
        />
      )}
      <ServerTargetHints targets={targets} />
    </Card>
  );
}
