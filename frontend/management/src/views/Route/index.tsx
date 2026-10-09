/**
 * 系统路由管理
 *
 * 把宿主机的内核路由表搬进界面：默认网关、网卡直连路由、静态路由与
 * 策略路由（ip rule）一览；静态路由与策略路由支持面板内增删，并可按需
 * 写入系统网络配置（重启后保留）。
 *
 * 面板以二进制形式直接运行在宿主机上（root），管理本机路由无需额外配置。
 */
import { Alert, Card, Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import { useRoute } from "@/hooks/useRoute";
import PoliciesTab from "./PoliciesTab";
import RouteStatusCard from "./RouteStatusCard";
import RoutesTab from "./RoutesTab";
import "./route.css";

export default function ManagerRoute() {
  const route = useRoute();
  const permission = route.status?.permission;

  return (
    <div>
      <PageTitle
        title="系统路由管理"
        subTitle="查看内核路由表与策略路由，管理静态路由（经 iproute2，需 root 权限）"
      />
      {route.status && !route.status.available && (
        <Alert
          className="rt-alert"
          type="error"
          showIcon
          message="未检测到 ip 命令（iproute2）"
          description={permission?.hint}
        />
      )}
      {permission && !permission.can_write && route.status?.available && (
        <Alert
          className="rt-alert"
          type="warning"
          showIcon
          message="权限不足，路由只读"
          description={
            <>
              {permission.reason}
              {permission.hint ? `（${permission.hint}）` : ""}
            </>
          }
        />
      )}
      <RouteStatusCard status={route.status} loading={route.loading} />
      <Card size="small" className="rt-list-card">
        <Tabs
          defaultActiveKey="routes"
          items={[
            {
              key: "routes",
              label: `路由表 (${route.rules.length})`,
              children: (
                <RoutesTab
                  rows={route.rows}
                  tables={route.tables}
                  devices={route.status?.devices || []}
                  filters={route.filters}
                  loading={route.loading}
                  writable={route.writable}
                  onFilterChange={route.changeFilter}
                  onRefresh={route.reload}
                />
              ),
            },
            {
              key: "policies",
              label: `策略路由 (${route.policies.length})`,
              children: (
                <PoliciesTab
                  rows={route.policies}
                  loading={route.loading}
                  writable={route.writable}
                  onRefresh={route.reload}
                />
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
}
