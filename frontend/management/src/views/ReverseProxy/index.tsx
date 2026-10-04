/** 网站管理列表 */
import { useEffect, useState } from "react";
import { Button, Card, Space, Table, message } from "antd";
import {
  FileTextOutlined,
  PlusOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import type {
  ProxyBindItem,
  ProxyFormData,
} from "@/types/manager/network/request";
import type {
  ProxyDetailResult,
  ProxyItem,
  ProxyServerStatusResult,
} from "@/types/manager/network/proxy";
import {
  getProxyServerStatus,
  scanProxySites,
  setProxyServerDefault,
} from "@/api/proxy";
import { reportError } from "@/utils/error";
import { useProxy } from "@/hooks/useProxy";
import ProxyColumns from "./ProxyColumns";
import ProxyForm from "./ProxyForm";
import ProxyDetail from "./ProxyDetail";
import ProxyConfigPreview from "./ProxyConfigPreview";
import ProxyToolbar from "./ProxyToolbar";
import ServerStatusCard from "./ServerStatusCard";
import ConfigFileDrawer from "./ConfigFileDrawer";

export default function ManagerReverseProxy() {
  const proxy = useProxy();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<ProxyItem | null>(null);
  const [editBinds, setEditBinds] = useState<ProxyBindItem[]>([]);
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<ProxyDetailResult | null>(null);
  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewRecord, setPreviewRecord] = useState<ProxyItem | null>(null);
  const [serverStatus, setServerStatus] =
    useState<ProxyServerStatusResult | null>(null);
  const [settingDefault, setSettingDefault] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [editorOpen, setEditorOpen] = useState(false);

  useEffect(() => {
    getProxyServerStatus()
      .then(setServerStatus)
      .catch((e) => message.error(reportError(e, "加载网站服务状态失败")));
  }, []);

  const handleCreate = () => {
    setEditRecord(null);
    setEditBinds([]);
    setFormOpen(true);
  };

  const handleEdit = async (record: ProxyItem) => {
    setEditRecord(record);
    setEditBinds(await proxy.loadBinds(record));
    setFormOpen(true);
  };

  const handleView = async (record: ProxyItem) => {
    const res = await proxy.loadDetail(record);
    if (!res) return;
    setDetail(res);
    setDetailOpen(true);
  };

  const handlePreview = (record: ProxyItem) => {
    setPreviewRecord(record);
    setPreviewOpen(true);
  };

  const handleSubmit = async (
    formData: ProxyFormData,
    binds: ProxyBindItem[],
  ) => {
    try {
      await proxy.submit(editRecord?.uuid, formData, binds);
      setFormOpen(false);
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  const defaultServer = serverStatus?.default || "";

  const handleSetDefault = async (server: string) => {
    setSettingDefault(true);
    try {
      const res = await setProxyServerDefault(server);
      setServerStatus(res);
      message.success(server ? "默认服务已更新" : "已恢复自动检测");
    } catch (err) {
      message.error(reportError(err, "设置默认服务失败"));
    } finally {
      setSettingDefault(false);
    }
  };

  /** 扫描已安装 Web 服务的站点并同步到站点库（外部站点纳管 + 失效清理） */
  const handleScan = async () => {
    setScanning(true);
    try {
      const res = await scanProxySites();
      message.success(
        `扫描完成：目标服务 ${res.targets} 个，新增 ${res.imported}，更新 ${res.updated}，清理 ${res.removed}${
          res.migrated ? `，caddy 内嵌站点拆分 ${res.migrated}` : ""
        }${res.skipped ? `，跳过 ${res.skipped}` : ""}`,
      );
      if (res.errors?.length) {
        message.warning(res.errors.slice(0, 3).join("；"));
      }
      proxy.search();
    } catch (err) {
      message.error(reportError(err, "扫描同步失败"));
    } finally {
      setScanning(false);
    }
  };

  return (
    <div>
      <PageTitle
        title="网站管理"
        extra={
          <Space size={8}>
            <Button
              icon={<SyncOutlined />}
              loading={scanning}
              onClick={handleScan}
              title="扫描已安装 Web 服务的站点配置，外部创建的站点自动入库纳管"
            >
              扫描同步
            </Button>
            <Button
              icon={<FileTextOutlined />}
              onClick={() => setEditorOpen(true)}
            >
              配置文件
            </Button>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={handleCreate}
            >
              新增网站
            </Button>
          </Space>
        }
      />
      <ServerStatusCard
        status={serverStatus}
        settingDefault={settingDefault}
        onSetDefault={handleSetDefault}
      />
      <ProxyToolbar
        filters={proxy.filters}
        onFiltersChange={(f) => proxy.setFilters(f)}
        onSearch={proxy.search}
        onReset={proxy.reset}
      />
      <Card>
        <Table<ProxyItem>
          rowKey="uuid"
          loading={proxy.loading}
          rowClassName={() => "row-clickable"}
          onRow={(record) => ({ onClick: () => handleView(record) })}
          columns={ProxyColumns({
            onEdit: handleEdit,
            onDelete: proxy.remove,
            onPreview: handlePreview,
            onToggle: proxy.toggle,
          })}
          dataSource={proxy.data}
          pagination={{
            current: proxy.page,
            pageSize: proxy.pageSize,
            total: proxy.total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: proxy.changePage,
          }}
        />
      </Card>
      <ProxyForm
        open={formOpen}
        record={editRecord}
        initialBinds={editBinds}
        defaultType={defaultServer}
        onCancel={() => setFormOpen(false)}
        onSubmit={handleSubmit}
      />
      <ProxyDetail
        open={detailOpen}
        detail={detail}
        onClose={() => setDetailOpen(false)}
      />
      <ProxyConfigPreview
        open={previewOpen}
        record={previewRecord}
        defaultType={defaultServer}
        onClose={() => setPreviewOpen(false)}
      />
      <ConfigFileDrawer
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
      />
    </div>
  );
}
