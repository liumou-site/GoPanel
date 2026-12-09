/** 容器页标题区的当前引擎提示：并入页头，不再单独占一行 Alert。 */
import { InfoCircleOutlined } from "@ant-design/icons";
import { Tooltip, Typography } from "antd";
import type { DockerRuntimeState } from "@/types/manager/settings/container_engine";

/** 各引擎的一句话摘要；详细说明放在悬浮提示里，避免撑高页头。 */
const ENGINE_SUMMARIES: Record<string, string> = {
  kiri: "容器 / 镜像 / 网络 / 卷可用；镜像源在「配置」Tab 修改",
  podman: "列表默认只显示当前引擎；可切「全部引擎」聚合查看",
  nerdctl: "Docker API 兼容；Docker 专属配置入口自动隐藏",
  lxc: "已有容器可管理；镜像、网络、卷与编排入口已调整",
};

/** 各引擎的完整说明（与旧 Alert 文案保持一致）。 */
const ENGINE_DETAILS: Record<string, string> = {
  kiri: "容器、镜像、网络与卷照常管理；镜像源与不安全仓库请在「配置」Tab 内修改，保存后自动热加载，无需手写配置文件。",
  nerdctl:
    "标准 nerdctl 通过面板内置的 Docker API 适配桥接入：容器、镜像、网络、卷与网站管理照常使用。Docker 专属的 daemon.json 与守护进程安全重启会自动隐藏。",
  lxc: "标准 LXC 通过面板内置适配桥接入：已有容器的列表、详情、启停、暂停、日志、终端与网站识别可用。LXC 镜像是独立语义，已在「镜像」Tab 提供国内高校加速站、缓存、上传归档、PVE 模板缓存 / 自定义目录中的本地模板文件，以及从镜像创建容器；网络/卷/compose 无等价语义，页面隐藏。",
  podman:
    "容器与镜像列表默认只展示当前纳管引擎的数据；需要总览时在列表「引擎」筛选里切到「全部引擎」，即可聚合本机全部引擎（含普通用户的 rootless Podman / 用户态 Kiri），行上标注归属并可按引擎筛选；详情/删除等操作按归属路由，创建仍落到「引擎」Tab 里选择的默认引擎。",
};

export default function ContainerEngineNotice({
  runtime,
  label,
}: {
  runtime: DockerRuntimeState | null;
  label: string;
}) {
  const kind = runtime?.kind || "docker";
  const summary = ENGINE_SUMMARIES[kind] || "";
  const detail = ENGINE_DETAILS[kind] || "";
  const owner =
    runtime?.owner && runtime.owner !== "root"
      ? `（${runtime.owner} 用户）`
      : "";
  return (
    <div className="container-engine-notice">
      <InfoCircleOutlined className="container-engine-notice-icon" />
      <Typography.Text strong className="container-engine-notice-title">
        当前纳管 {label} 容器引擎{owner}
      </Typography.Text>
      {summary ? (
        <Tooltip title={detail} placement="bottomLeft">
          <Typography.Text
            type="secondary"
            className="container-engine-notice-summary"
            ellipsis
          >
            {summary}
          </Typography.Text>
        </Tooltip>
      ) : null}
    </div>
  );
}
