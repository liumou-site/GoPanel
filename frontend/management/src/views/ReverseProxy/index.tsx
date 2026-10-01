/** 网站管理列表 */
import { useEffect, useState } from "react";
import { Button, Card, Space, Table, message } from "antd";
import {
  CloudUploadOutlined,
  FileTextOutlined,
  PlusOutlined,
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
} from "@/types/manager/network/response";
import { getProxyServerStatus, setProxyServerDefault } from "@/api/proxy";
import { importLocalConfigSync } from "@/api/config_sync";
import { reportError } from "@/utils/error";
import { useProxy } from "@/hooks/useProxy";
import ProxyColumns from "./ProxyColumns";
import ProxyForm from "./ProxyForm";
import ProxyDetail from "./ProxyDetail";
import ProxyConfigPreview from "./ProxyConfigPreview";
import ProxyDeployModal from "./ProxyDeployModal";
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
  const [importing, setImporting] = useState(false);
  const [editorOpen, setEditorOpen] = useState(false);
  const [deployOpen, setDeployOpen] = useState(false);
  const [deployRecord, setDeployRecord] = useState<ProxyItem | null>(null);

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
      await proxy.submit(editRecord?.id, formData, binds);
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

  /** 从本地 nginx/caddy 配置文件扫描并导入站点（初始化） */
  const handleImportLocal = async () => {
    setImporting(true);
    try {
      const res = await importLocalConfigSync();
      const imported = res.imported_proxies ?? 0;
      const skipped = res.skipped_proxies ?? 0;
      message.success(
        `从本地配置导入完成：新增 ${imported} 个站点，跳过已存在 ${skipped} 个`,
      );
      proxy.search();
    } catch (err) {
      message.error(reportError(err, "从本地配置导入失败"));
    } finally {
      setImporting(false);
    }
  };

  return (
    <div>
      <PageTitle
        title="网站管理"
        extra={
          <Space size={8}>
            <Button
              icon={<CloudUploadOutlined />}
              onClick={() => {
                setDeployRecord(null);
                setDeployOpen(true);
              }}
            >
              落盘部署
            </Button>
            <Button
              icon={<FileTextOutlined />}
              onClick={() => setEditorOpen(true)}
            >
              配置文件
            </Button>
            <Button loading={importing} onClick={handleImportLocal}>
              从本地配置初始化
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
          rowKey="id"
          loading={proxy.loading}
          columns={ProxyColumns({
            onView: handleView,
            onEdit: handleEdit,
            onDelete: proxy.remove,
            onPreview: handlePreview,
            onDeploy: (record) => {
              setDeployRecord(record);
              setDeployOpen(true);
            },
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
      <ProxyDeployModal
        open={deployOpen}
        record={deployRecord}
        onClose={() => setDeployOpen(false)}
        onApplied={proxy.search}
      />
    </div>
  );
}
