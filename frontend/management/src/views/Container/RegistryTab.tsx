/**
 * Docker 镜像仓库管理
 *
 * 托管私有镜像源：仓库地址 + 登录凭据（密码密文落库，接口不回传），
 * 列表分页展示网络访问与登录认证两路状态（认证仓库走 daemon /auth，
 * 匿名仓库探测 /v2/ 端点）。
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Space, Table, message } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  checkDockerRegistry,
  getDockerRegistries,
  getDockerRegistryCheckSettings,
  removeDockerRegistry,
  saveDockerRegistryCheckSettings,
} from "@/api/container_registry";
import type {
  DockerRegistryCheckSettings,
  DockerRegistryItem,
} from "@/types/container/registry";
import { reportError } from "@/utils/error";
import RegistryCheckSettings from "./RegistryCheckSettings";
import { buildRegistryColumns } from "./RegistryColumns";
import RegistryEditModal from "./RegistryEditModal";

const PAGE_SIZE_OPTIONS = [10, 20, 50, 100];

type CheckSettings = Pick<
  DockerRegistryCheckSettings,
  "enabled" | "interval_minutes"
>;

const DEFAULT_CHECK_SETTINGS: CheckSettings = {
  enabled: false,
  interval_minutes: 60,
};

export default function RegistryTab() {
  const [rows, setRows] = useState<DockerRegistryItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [checkingId, setCheckingId] = useState<number | null>(null);
  const [editOpen, setEditOpen] = useState(false);
  const [target, setTarget] = useState<DockerRegistryItem | null>(null);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [checkSettings, setCheckSettings] = useState<CheckSettings>(
    DEFAULT_CHECK_SETTINGS,
  );
  const [savingCheckSettings, setSavingCheckSettings] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getDockerRegistries({ page, page_size: pageSize });
      setRows(data.list);
      setTotal(data.total);
    } catch (err) {
      message.error(reportError(err, "查询镜像仓库失败"));
    } finally {
      setLoading(false);
    }
  }, [page, pageSize]);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    getDockerRegistryCheckSettings()
      .then((settings) =>
        setCheckSettings({
          enabled: settings.enabled,
          interval_minutes: settings.interval_minutes,
        }),
      )
      .catch(() => {
        // 设置读取失败不阻塞仓库列表，保留默认关闭状态
      });
  }, []);

  const saveCheckSettings = async () => {
    setSavingCheckSettings(true);
    try {
      const saved = await saveDockerRegistryCheckSettings(checkSettings);
      setCheckSettings({
        enabled: saved.enabled,
        interval_minutes: saved.interval_minutes,
      });
      message.success(
        saved.enabled
          ? `已开启连接定时检测，每 ${saved.interval_minutes} 分钟检查一次`
          : "已关闭连接定时检测",
      );
    } catch (err) {
      message.error(reportError(err, "保存镜像仓库检测设置失败"));
    } finally {
      setSavingCheckSettings(false);
    }
  };

  /** 连接检测：用返回的最新条目原地替换，避免整表刷新。 */
  const handleCheck = async (record: DockerRegistryItem) => {
    setCheckingId(record.id);
    try {
      const latest = await checkDockerRegistry(record.id);
      setRows((prev) => prev.map((r) => (r.id === latest.id ? latest : r)));
      const authOK =
        latest.auth_status === "success" ||
        latest.auth_status === "not_required";
      if (latest.network_status === "success" && authOK) {
        message.success(
          latest.auth_status === "not_required"
            ? `仓库 ${latest.url} 访问正常，匿名仓库无需登录`
            : `仓库 ${latest.url} 访问与登录检测通过`,
        );
      } else {
        const detail = [latest.network_message, latest.auth_message]
          .filter(Boolean)
          .join("；");
        message.warning(
          `仓库 ${latest.url} 检测未通过：${detail || "未知原因"}`,
        );
      }
    } catch (err) {
      message.error(reportError(err, "检测镜像仓库失败"));
    } finally {
      setCheckingId(null);
    }
  };

  const handleRemove = async (record: DockerRegistryItem) => {
    try {
      await removeDockerRegistry(record.id);
      message.success(`已删除仓库 ${record.name}`);
      if (rows.length === 1 && page > 1) {
        setPage(page - 1);
      } else {
        load();
      }
    } catch (err) {
      message.error(reportError(err, "删除镜像仓库失败"));
    }
  };

  const openEdit = (record: DockerRegistryItem | null) => {
    setTarget(record);
    setEditOpen(true);
  };

  const columns = buildRegistryColumns({
    checkingId,
    onCheck: handleCheck,
    onEdit: openEdit,
    onRemove: handleRemove,
  });

  return (
    <Card
      title="镜像仓库"
      extra={
        <Space>
          <Button icon={<ReloadOutlined />} onClick={load}>
            刷新
          </Button>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => openEdit(null)}
          >
            新增仓库
          </Button>
        </Space>
      }
    >
      <RegistryCheckSettings
        settings={checkSettings}
        saving={savingCheckSettings}
        onChange={setCheckSettings}
        onSave={saveCheckSettings}
      />
      <Table<DockerRegistryItem>
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        scroll={{ x: 1430 }}
        pagination={{
          current: page,
          pageSize,
          total,
          showSizeChanger: true,
          pageSizeOptions: PAGE_SIZE_OPTIONS,
          showQuickJumper: true,
          showTotal: (value) => `共 ${value} 个仓库`,
          onChange: (nextPage, nextSize) => {
            if (nextSize !== pageSize) {
              setPageSize(nextSize);
              setPage(1);
              return;
            }
            setPage(nextPage);
          },
        }}
        locale={{ emptyText: "尚未添加镜像仓库；私有镜像拉取可先在此托管凭据" }}
      />
      {/* 新增 / 编辑仓库弹窗：target=null 为新增 */}
      <RegistryEditModal
        open={editOpen}
        target={target}
        onCancel={() => setEditOpen(false)}
        onDone={() => {
          setEditOpen(false);
          load();
        }}
      />
    </Card>
  );
}
