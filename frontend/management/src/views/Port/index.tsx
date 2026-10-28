/**
 * 主机端口监控
 *
 * 展示主机上处于监听状态的端口及其关联信息：
 * 端口号、协议、监听地址、进程号、进程路径、所属用户，
 * 并标注该端口在防火墙中是否已放行（便于发现暴露未登记的端口）。
 */
import { Card, Table } from "antd";
import PageTitle from "@/components/PageTitle";
import type { ListeningPort } from "@/types/port/response";
import { usePort } from "@/hooks/usePort";
import PortAlerts from "./PortAlerts";
import PortFilters from "./PortFilters";
import PortSummary from "./PortSummary";
import PortDetailDrawer from "./PortDetailDrawer";
import ProcessNetSpeed from "./ProcessNetSpeed";
import { PortColumns } from "./PortColumns";
import "./port.css";

export default function ManagerPort() {
  const port = usePort();

  return (
    <div>
      <PageTitle
        title="端口监控"
        subTitle="展示主机监听端口、关联进程、防火墙放行状态与进程实时网速"
      />
      <PortAlerts data={port.data} />
      <PortSummary summary={port.data?.summary} loading={port.loading} />
      <Card size="small" className="pm-list-card">
        <PortFilters
          value={port.filters}
          userOptions={port.userOptions}
          loading={port.loading}
          onFilterChange={(patch) => port.changeFilter(patch)}
          onKeywordChange={(v) => port.changeFilter({ keyword: v }, false)}
          onSearch={() => port.load()}
          onRefresh={() => port.load()}
        />
        <Table<ListeningPort>
          rowKey={(r) => `${r.protocol}-${r.address}-${r.port}-${r.pid}`}
          size="small"
          loading={port.loading}
          columns={PortColumns(port.openDetail)}
          dataSource={port.rows}
          pagination={{ pageSize: 20, showSizeChanger: true }}
          scroll={{ x: 1200 }}
        />
      </Card>
      <ProcessNetSpeed />
      <PortDetailDrawer
        open={port.detailOpen}
        detail={port.detail}
        rules={port.detailRules}
        loading={port.detailLoading}
        firewall={port.data?.firewall}
        releasing={port.releasing}
        onRelease={port.release}
        onClose={port.closeDetail}
      />
    </div>
  );
}
