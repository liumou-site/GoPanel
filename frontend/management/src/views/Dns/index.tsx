/** DNS 解析记录页：多数据源（dns-go / 云平台账号）只读查看 */
import { Alert, Card, Table, Typography } from "antd";
import PageTitle from "@/components/PageTitle";
import { useDnsRecords } from "@/hooks/useDns";
import DnsRecordToolbar from "./DnsRecordToolbar";
import { DnsRecordColumns } from "./DnsRecordColumns";

export default function ManagerDns() {
  const dns = useDnsRecords();

  return (
    <div>
      <PageTitle
        title="DNS 解析记录"
        subTitle="记录只读查看：如需修改请前往对应云平台或 dns-go 管理台操作"
      />
      {dns.available.length === 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="暂无可用的 DNS 数据源"
          description={
            <Typography.Text type="secondary">
              请在
              <Typography.Link href="#/manager/dns/accounts">
                DNS 账号
              </Typography.Link>
              页面添加并启用云平台账号（凭据校验通过），或配置 dns-go
              联动环境变量（GOPANEL_DNSGO_BASE_URL / GOPANEL_DNSGO_API_KEY）。
            </Typography.Text>
          }
        />
      )}
      {dns.sources.length > dns.available.length && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message="部分数据源不可用已隐藏"
          description={
            <Typography.Text type="secondary">
              {dns.sources
                .filter((s) => !s.ok)
                .map((s) => `${s.name}：${s.message || "状态异常"}`)
                .join("；")}
            </Typography.Text>
          }
        />
      )}
      <Card size="small">
        <DnsRecordToolbar
          sources={dns.available}
          sourceId={dns.sourceId}
          onSourceChange={dns.setSourceId}
          domains={dns.domains}
          domain={dns.domain}
          onDomainChange={dns.setDomain}
          sourceKind={dns.current?.kind}
          host={dns.host}
          onHostChange={dns.setHost}
          onTypeChange={dns.setType}
          onSearch={dns.search}
          onRefresh={() => dns.load(dns.page, dns.pageSize, dns.host, dns.type)}
        />
        <Table
          rowKey={(r) => r.id || `${r.host}|${r.type}|${r.value}`}
          loading={dns.loading}
          columns={DnsRecordColumns()}
          dataSource={dns.rows}
          size="small"
          pagination={{
            current: dns.page,
            pageSize: dns.pageSize,
            total: dns.total,
            showTotal: (t) => `共 ${t} 条`,
            onChange: dns.changePage,
          }}
        />
      </Card>
    </div>
  );
}
