/** 网站管理列表 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Space, Table, message } from "antd";
import {
  FileTextOutlined,
  PlusOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import type { ProxyFormData } from "@/types/manager/network/request";
import type {
  ProxyDetailResult,
  ProxyItem,
  ProxyServerStatusResult,
  WebServerTarget,
} from "@/types/manager/network/proxy";
import {
  getProxyServerStatus,
  getProxyTargets,
  scanProxySites,
  setProxyServerDefault,
} from "@/api/proxy";
import { reportError } from "@/utils/error";
import { useProxy } from "@/hooks/useProxy";
import { useNode } from "@/context/NodeContext";
import ProxyColumns from "./ProxyColumns";
import ProxyForm from "./ProxyForm";
import ProxyDetail from "./ProxyDetail";
import ProxyToolbar from "./ProxyToolbar";
import ServerStatusCard from "./ServerStatusCard";
import ConfigFileDrawer from "./ConfigFileDrawer";

export default function ManagerReverseProxy() {
  const proxy = useProxy();
  const { nodes } = useNode();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<ProxyItem | null>(null);
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<ProxyDetailResult | null>(null);
  const [serverStatus, setServerStatus] =
    useState<ProxyServerStatusResult | null>(null);
  /** 可落盘目标（宿主机/容器两种形态，状态卡片标注可用性） */
  const [targets, setTargets] = useState<WebServerTarget[]>([]);
  const [settingDefault, setSettingDefault] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [editorOpen, setEditorOpen] = useState(false);

  useEffect(() => {
    getProxyServerStatus()
      .then(setServerStatus)
      .catch((e) => message.error(reportError(e, "加载网站服务状态失败")));
    // 目标列表失败不阻断页面：状态卡片按空列表降级（不展示落盘目标提示）
    getProxyTargets()
      .then((list) => setTargets(list ?? []))
      .catch(() => setTargets([]));
  }, []);

  /** 综合视图下所有写操作都必须先落到具体节点，避免改错机器 */
  const requireNode = (): boolean => {
    if (!proxy.isAll) return true;
    message.warning("综合视图只读：请先在右上角切换到具体节点再操作");
    return false;
  };

  const handleCreate = () => {
    if (!requireNode()) return;
    setEditRecord(null);
    setFormOpen(true);
  };

  const handleEdit = (record: ProxyItem) => {
    if (!requireNode()) return;
    setEditRecord(record);
    setFormOpen(true);
  };

  /** 名称点击查看详情；整行不再可点，避免点空行时误弹详情 */
  const handleView = useCallback(
    async (record: ProxyItem) => {
      const res = await proxy.loadDetail(record);
      if (!res) return;
      setDetail(res);
      setDetailOpen(true);
    },
    [proxy],
  );

  const handleSubmit = async (formData: ProxyFormData) => {
    try {
      await proxy.submit(editRecord?.uuid, formData);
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
        targets={targets}
        settingDefault={settingDefault}
        onSetDefault={handleSetDefault}
      />
      <ProxyToolbar
        filters={proxy.filters}
        onFiltersChange={(f) => proxy.setFilters(f)}
        onSearch={proxy.search}
        onReset={proxy.reset}
        isAll={proxy.isAll}
        nodes={nodes}
        nodeFilter={proxy.nodeFilter}
        onNodeFilterChange={(value) => {
          proxy.setNodeFilter(value === "" ? "" : value);
          proxy.changePage(1, proxy.pageSize);
        }}
      />
      <Card>
        <Table<ProxyItem>
          rowKey="uuid"
          loading={proxy.loading}
          columns={ProxyColumns({
            showNode: proxy.isAll,
            onView: handleView,
            onEdit: handleEdit,
            onDelete: (record) => {
              if (requireNode()) void proxy.remove(record);
            },
            onToggle: (record, active) => {
              if (requireNode()) void proxy.toggle(record, active);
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
        defaultType={defaultServer}
        onCancel={() => setFormOpen(false)}
        onSubmit={handleSubmit}
      />
      <ProxyDetail
        open={detailOpen}
        detail={detail}
        onClose={() => setDetailOpen(false)}
      />
      <ConfigFileDrawer
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
      />
    </div>
  );
}
