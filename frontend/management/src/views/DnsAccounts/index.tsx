/** 云平台 DNS 账号管理页（独立于 DNS 解析记录；列表数据逻辑见 useDnsAccounts） */
import { useEffect, useState } from "react";
import { Button, Card, Input, Select, Space, Table, message } from "antd";
import {
  ApiOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import {
  addDNSAccount,
  editDNSAccount,
  getDNSProviders,
} from "@/api/dns_account";
import type {
  CertProviderItem,
  DNSAccountItem,
  DNSProviderItem,
} from "@/types/dns/account/response";
import type { DNSAccountFormData } from "@/types/dns/account/request";
import { useDnsAccounts } from "@/hooks/useDnsAccounts";
import DNSAccountForm from "./DNSAccountForm";
import DNSConnSettings from "./DNSConnSettings";
import { DnsColumns } from "./DnsColumns";
import { reportError } from "@/utils/error";
import "./dns.css";

/** 编辑回填时的账号资源信息（凭据只带脱敏预览） */
type EditRecord = DNSAccountFormData & {
  id: number;
  uuid: string;
  access_key_mask?: string;
  secret_mask?: string;
  token_mask?: string;
};

export default function DnsAccounts() {
  const accounts = useDnsAccounts();
  const [providers, setProviders] = useState<DNSProviderItem[]>([]);
  const [certProviders, setCertProviders] = useState<CertProviderItem[]>([]);
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<EditRecord | null>(null);

  // 厂商元信息只拉一次（供筛选下拉与表单使用）
  useEffect(() => {
    getDNSProviders()
      .then((res) => {
        setProviders(res.list || []);
        setCertProviders(res.cert_providers || []);
      })
      .catch((err) => message.error(reportError(err, "加载厂商列表失败")));
  }, []);

  const handleSubmit = async (data: DNSAccountFormData) => {
    try {
      if (editRecord?.id) {
        await editDNSAccount(editRecord.id, data);
        message.success("账号已更新");
      } else {
        await addDNSAccount(data);
        message.success("账号已新增");
      }
      setFormOpen(false);
      setEditRecord(null);
      await accounts.reload();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  const columns = DnsColumns({
    onEdit: (record: DNSAccountItem) => {
      // 自动带入账号资源信息（凭据不下发明文，仅带脱敏预览与证书渠道）
      setEditRecord({
        id: record.id,
        uuid: record.uuid,
        name: record.name,
        provider: record.provider,
        region: record.region,
        remark: record.remark,
        enabled: record.enabled,
        cert_provider: record.cert_provider,
        cert_endpoint: record.cert_endpoint,
        access_key_mask: record.access_key_mask,
        secret_mask: record.secret_mask,
        token_mask: record.token_mask,
      });
      setFormOpen(true);
    },
    onDelete: (record) => void accounts.remove(record),
    onCheck: (record) => void accounts.check(record),
    checkingId: accounts.checkingUuid,
  });

  return (
    <div>
      <PageTitle title="DNS 账号" />
      <Card size="small" style={{ marginBottom: 16 }}>
        <Space wrap>
          <Input
            prefix={<SearchOutlined />}
            placeholder="按名称 / 厂商关键字筛选"
            value={accounts.keyword}
            onChange={(e) => accounts.setKeyword(e.target.value)}
            onPressEnter={accounts.search}
            style={{ width: 220 }}
            allowClear
          />
          <Select
            placeholder="启用状态"
            value={accounts.enabled}
            onChange={accounts.setEnabled}
            style={{ width: 120 }}
            allowClear
            options={[
              { value: "on", label: "启用" },
              { value: "off", label: "停用" },
            ]}
          />
          <Select
            placeholder="厂商"
            value={accounts.provider}
            onChange={accounts.setProvider}
            style={{ width: 180 }}
            allowClear
            options={providers.map((p) => ({ value: p.value, label: p.label }))}
          />
          <Button
            type="primary"
            icon={<SearchOutlined />}
            onClick={accounts.search}
          >
            查询
          </Button>
          <Button onClick={accounts.reset}>重置</Button>
        </Space>
      </Card>
      <DNSConnSettings onSaved={() => void accounts.reload()} />
      <Card
        size="small"
        title="云平台 DNS 账号"
        extra={
          <Space>
            <Button
              icon={<ApiOutlined />}
              loading={accounts.checkingAll}
              onClick={() => void accounts.checkAll()}
            >
              全部检测
            </Button>
            <Button
              icon={<ReloadOutlined />}
              onClick={() => void accounts.reload()}
            >
              刷新
            </Button>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                setEditRecord(null);
                setFormOpen(true);
              }}
            >
              新增账号
            </Button>
          </Space>
        }
      >
        <Table
          rowKey="id"
          loading={accounts.loading}
          columns={columns}
          dataSource={accounts.rows}
          size="small"
          pagination={{
            current: accounts.page,
            pageSize: accounts.pageSize,
            total: accounts.total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: accounts.changePage,
          }}
        />
        <DNSAccountForm
          open={formOpen}
          isEdit={!!editRecord}
          providers={providers}
          certProviders={certProviders}
          record={editRecord}
          onCancel={() => {
            setFormOpen(false);
            setEditRecord(null);
          }}
          onSubmit={handleSubmit}
        />
      </Card>
    </div>
  );
}
