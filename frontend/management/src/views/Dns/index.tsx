/** dns-go 域名解析记录联动管理页 */
import { useState } from "react";
import { Card, Table, Typography, message } from "antd";
import PageTitle from "@/components/PageTitle";
import type { DNSRecord } from "@/types/dns/response";
import { reportError } from "@/utils/error";
import { useDnsRecords } from "@/hooks/useDns";
import DnsRecordEditModal from "./DnsRecordEditModal";
import DnsRecordToolbar from "./DnsRecordToolbar";
import { DnsRecordColumns } from "./DnsRecordColumns";

export default function ManagerDns() {
  const dns = useDnsRecords();
  const [editOpen, setEditOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<DNSRecord | null>(null);
  const [editValue, setEditValue] = useState("");
  const [editTTL, setEditTTL] = useState(600);

  const openEdit = (record: DNSRecord) => {
    setEditRecord(record);
    setEditValue(record.value);
    setEditTTL(record.ttl);
    setEditOpen(true);
  };

  const handleEdit = async () => {
    if (!editRecord) return;
    try {
      await dns.update(editRecord, editValue, editTTL);
      setEditOpen(false);
    } catch (err) {
      message.error(reportError(err, "更新失败"));
    }
  };

  return (
    <div>
      <PageTitle title="DNS 解析记录" />
      {dns.configured === false && (
        <Card size="small" style={{ marginBottom: 16 }}>
          dns-go 联动凭据已改为库内托管：云厂商（阿里云 / DNSPod / Cloudflare
          等）凭据请在
          <Typography.Link href="#/manager/dns/accounts">
            DNS 账号
          </Typography.Link>
          页面配置，不再依赖环境变量。
        </Card>
      )}
      <Card size="small">
        <DnsRecordToolbar
          host={dns.host}
          onHostChange={dns.setHost}
          onTypeChange={dns.setType}
          onSearch={dns.search}
          onRefresh={() => dns.load(dns.page, dns.pageSize, dns.host, dns.type)}
        />
        <Table
          rowKey="id"
          loading={dns.loading}
          columns={DnsRecordColumns({ onEdit: openEdit })}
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
      <DnsRecordEditModal
        open={editOpen}
        record={editRecord}
        value={editValue}
        ttl={editTTL}
        onValueChange={setEditValue}
        onTtlChange={setEditTTL}
        onOk={handleEdit}
        onCancel={() => setEditOpen(false)}
      />
    </div>
  );
}
