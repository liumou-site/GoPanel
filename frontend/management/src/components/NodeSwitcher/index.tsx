/**
 * 节点切换器 — 当前资源节点选择 + 资源页顶部提示条
 *
 * 两处使用：
 *   - NodeSwitcher：头部紧凑下拉，全局随时切换；
 *   - NodeBanner：资源管理页顶部的提示条，明确「现在管的是哪台机器」，
 *     并给出一键回本机。远程节点实时数据（指标流 / Docker 日志 / 终端）
 *     经主节点 ↔ 子节点 WebSocket 隧道同步（见 api/client/node.ts）。
 */
import { Select, Tag } from "antd";
import { CloudServerOutlined, WarningOutlined } from "@ant-design/icons";
import { ALL_NODES_KEY, LOCAL_NODE_KEY, useNode } from "@/context/NodeContext";
import type { HostNodeItem } from "@/types/host/response";
import { equalsCI } from "@/utils/strEq";
import "./node-switcher.css";

/**
 * 受管节点生效的路由前缀（与 @/api/client/node 的资源域白名单一一对应）。
 * 只有这些页面才展示节点提示条：其他页面（节点管理、设置、升级…）恒定作用于本机。
 */
const RESOURCE_ROUTES = [
  // 仪表盘（宿主机性能）也跟随节点：选中节点后展示的是该节点的运行信息
  "/dashboard",
  "/manager/upstream",
  "/manager/proxy",
  "/manager/services",
  "/manager/dns",
  "/manager/certificate",
  "/manager/docker",
  "/manager/database",
  "/manager/file",
  "/manager/firewall",
  "/manager/port",
  "/manager/route",
  "/manager/cron",
  // 主节点代管理：SSH / 应用商店 / 任务中心
  "/manager/ssh",
  "/manager/store",
  "/manager/tasks",
];

/** 当前路由是否为节点作用域的资源管理页 */
export function isResourceRoute(pathname: string): boolean {
  return RESOURCE_ROUTES.some(
    (prefix) => pathname === prefix || pathname.startsWith(prefix + "/"),
  );
}

/** 节点状态标签 */
function statusTag(status: string) {
  switch (status) {
    case "online":
      return <Tag color="green">在线</Tag>;
    case "offline":
      return <Tag color="red">离线</Tag>;
    default:
      return <Tag>未知</Tag>;
  }
}

/** 头部紧凑节点下拉 */
export function NodeSwitcher() {
  const { nodes, current, loading, switchNode } = useNode();
  return (
    <Select
      size="small"
      className="gpt-node-switcher"
      value={current?.uuid || LOCAL_NODE_KEY}
      onChange={switchNode}
      loading={loading}
      popupMatchSelectWidth={false}
      title="选择要管理的节点"
      options={[
        { value: ALL_NODES_KEY, label: "全部节点（综合）" },
        { value: LOCAL_NODE_KEY, label: "本机（主节点）" },
        ...nodes.map((node: HostNodeItem) => ({
          value: node.uuid,
          label: node.name + (equalsCI(node.status, "online") ? "" : " · 离线"),
        })),
      ]}
    />
  );
}

/**
 * 资源页节点提示条：仅在「选中非本机节点 / 综合视图」时渲染。
 *
 * 两类页面分开说明：
 *   - 资源域页面：数据跟随所选节点（切换后整页重挂载重新拉取）；
 *   - 非资源域页面（节点管理、SSH、商店、任务中心等面板自身功能）：恒定作用于
 *     本机，这里显式说明一句——否则用户切了节点却在本机数据页上打转，会误以为
 *     「切换没生效」。
 */
export function NodeBanner({ pathname }: { pathname: string }) {
  const { nodes, current, isLocal, isAll, switchNode } = useNode();
  if (isLocal || !current) return null;
  if (!isResourceRoute(pathname)) {
    return (
      <div className="gpt-node-banner">
        <CloudServerOutlined className="gpt-node-banner-icon" />
        <span className="gpt-node-banner-text">
          当前选中：<b>{current.name}</b>
        </span>
        <span className="gpt-node-banner-tip">
          <WarningOutlined /> 本页面固定管理本机（该功能暂未开放到受管节点）
        </span>
        <button
          type="button"
          className="gpt-node-banner-back"
          onClick={() => switchNode(LOCAL_NODE_KEY)}
        >
          切到本机
        </button>
      </div>
    );
  }
  if (isAll) {
    // 综合视图：网站管理 / 防火墙按节点汇总；仪表盘（CPU、磁盘、系统信息等）
    // 这类只能单节点展示的数据默认显示主节点，明确切到子节点后才展示该节点实际数据
    return (
      <div className="gpt-node-banner">
        <CloudServerOutlined className="gpt-node-banner-icon" />
        <span className="gpt-node-banner-text">
          当前为<b>综合视图</b>：网站管理、防火墙按节点汇总（可筛选节点）
        </span>
        <span className="gpt-node-banner-tip">
          <WarningOutlined />{" "}
          CPU、磁盘、系统信息等单节点数据默认展示主节点；切换到具体节点后展示该节点实际数据；写操作请先在右上角切换到具体节点
        </span>
        <button
          type="button"
          className="gpt-node-banner-back"
          onClick={() => switchNode(LOCAL_NODE_KEY)}
        >
          切到本机
        </button>
      </div>
    );
  }
  const detail = nodes.find((item: HostNodeItem) => item.uuid === current.uuid);

  return (
    <div className="gpt-node-banner">
      <CloudServerOutlined className="gpt-node-banner-icon" />
      <span className="gpt-node-banner-text">
        当前管理节点：<b>{current.name}</b>
        {detail ? statusTag(detail.status) : null}
      </span>
      <span className="gpt-node-banner-tip">
        <WarningOutlined /> 远程节点实时数据经主节点与子节点 WebSocket 通道同步
      </span>
      <button
        type="button"
        className="gpt-node-banner-back"
        onClick={() => switchNode(LOCAL_NODE_KEY)}
      >
        返回本机
      </button>
    </div>
  );
}
