/** 云平台 DNS 账号管理页（独立于 DNS 解析记录） */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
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
  checkAllDNSAccounts,
  checkDNSAccount,
  deleteDNSAccount,
  editDNSAccount,
  getDNSAccountList,
  getDNSProviders,
} from "@/api/dns_account";
import type {
  CertProviderItem,
  DNSAccountItem,
  DNSProviderItem,
} from "@/types/dns/account/response";
import type { DNSAccountFormData } from "@/types/dns/account/request";
import DNSAccountForm from "./DNSAccountForm";
import DNSConnSettings from "./DNSConnSettings";
import { DnsColumns } from "./DnsColumns";
import "./dns.css";

export default function DnsAccounts() {
  const [rows, setRows] = useState<DNSAccountItem[]>([]);
  const [providers, setProviders] = useState<DNSProviderItem[]>([]);
  const [certProviders, setCertProviders] = useState<CertProviderItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<
    | (DNSAccountFormData & {
        id: number;
        uuid: string;
        access_key_mask?: string;
        secret_mask?: string;
        token_mask?: string;
      })
    | null
  >(null);
  const [keyword, setKeyword] = useState("");
  const [enabled, setEnabled] = useState<string | undefined>();
  const [provider, setProvider] = useState<string | undefined>();
  const [checkingUuid, setCheckingUuid] = useState<string | null>(null);
  const [checkingAll, setCheckingAll] = useState(false);

  const load = useCallback(
    async (kw = keyword, en = enabled, pv = provider) => {
      setLoading(true);
      try {
        const res = await getDNSAccountList({
          page: 1,
          size: 100,
          keyword: kw || undefined,
          enabled: en,
          provider: pv,
        });
        setRows(res.list || []);
      } catch (err) {
        message.error(reportError(err, "加载 DNS 账号失败"));
      } finally {
        setLoading(false);
      }
    },
    [keyword, enabled, provider],
  );

  const search = useCallback(() => {
    load(keyword, enabled, provider);
  }, [load, keyword, enabled, provider]);

  const reset = useCallback(() => {
    setKeyword("");
    setEnabled(undefined);
    setProvider(undefined);
    load("", undefined, undefined);
  }, [load]);

  useEffect(() => {
    load();
    getDNSProviders()
      .then((res) => {
        setProviders(res.list || []);
        setCertProviders(res.cert_providers || []);
      })
      .catch((err) => message.error(reportError(err, "加载厂商列表失败")));
  }, [load]);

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
      load();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  const handleDelete = async (record: DNSAccountItem) => {
    try {
      await deleteDNSAccount(record.id);
      message.success("删除成功");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  /** 检测单个账号连接（结果由后端回写，刷新列表即可看到状态与检测时间） */
  const handleCheck = async (record: DNSAccountItem) => {
    setCheckingUuid(record.uuid);
    try {
      const res = await checkDNSAccount(record.uuid);
      if (res.ok) {
        message.success(
          `${record.provider_name} 连接成功（耗时 ${res.latency_ms} ms）`,
        );
      } else {
        message.error(res.message || "连接失败，请检查凭据");
      }
      load();
    } catch (err) {
      message.error(reportError(err, "检测失败"));
    } finally {
      setCheckingUuid(null);
    }
  };

  /** 检测全部账号连接（逐个探测后批量回写状态） */
  const handleCheckAll = async () => {
    setCheckingAll(true);
    try {
      const res = await checkAllDNSAccounts();
      if (res.fail > 0) {
        message.warning(
          `检测完成：${res.total} 个账号，正常 ${res.ok} 个，异常 ${res.fail} 个`,
        );
      } else {
        message.success(`检测完成：${res.total} 个账号全部正常`);
      }
      load();
    } catch (err) {
      message.error(reportError(err, "全部检测失败"));
    } finally {
      setCheckingAll(false);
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
    onDelete: handleDelete,
    onCheck: handleCheck,
    checkingId: checkingUuid,
  });

  return (
    <div>
      <PageTitle title="DNS 账号" />
      <Card size="small" style={{ marginBottom: 16 }}>
        <Space wrap>
          <Input
            prefix={<SearchOutlined />}
            placeholder="按名称 / 厂商关键字筛选"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={search}
            style={{ width: 220 }}
            allowClear
          />
          <Select
            placeholder="启用状态"
            value={enabled}
            onChange={setEnabled}
            style={{ width: 120 }}
            allowClear
            options={[
              { value: "on", label: "启用" },
              { value: "off", label: "停用" },
            ]}
          />
          <Select
            placeholder="厂商"
            value={provider}
            onChange={setProvider}
            style={{ width: 180 }}
            allowClear
            options={providers.map((p) => ({ value: p.value, label: p.label }))}
          />
          <Button type="primary" icon={<SearchOutlined />} onClick={search}>
            查询
          </Button>
          <Button onClick={reset}>重置</Button>
        </Space>
      </Card>
      <DNSConnSettings onSaved={() => load()} />
      <Card
        size="small"
        title="云平台 DNS 账号"
        extra={
          <Space>
            <Button
              icon={<ApiOutlined />}
              loading={checkingAll}
              onClick={handleCheckAll}
            >
              全部检测
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => load()}>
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
          loading={loading}
          columns={columns}
          dataSource={rows}
          size="small"
          pagination={false}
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
