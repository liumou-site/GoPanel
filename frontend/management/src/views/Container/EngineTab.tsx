/**
 * 容器管理 — 引擎
 * 以数据表展示已有引擎并快速切换；添加入口支持本机用户级引擎与远程 tcp 引擎。
 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Button, Card, Form, Space, Typography, message } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import {
  getContainerEngine,
  removeRemoteContainerEngine,
  removeUserContainerEngine,
  saveContainerEngine,
} from "@/api/container_engine";
import type {
  ContainerEngineOverview,
  RemoteEngineEntry,
} from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";
import AddEngineModal from "./AddEngineModal";
import EngineCapabilitiesModal from "./EngineCapabilitiesModal";
import EngineDisplaySelect from "./EngineDisplaySelect";
import EngineTable, { type EngineRow } from "./EngineTable";
import RemoteEngineTLSModal from "./RemoteEngineTLSModal";
import { useContainerCapabilities } from "./useContainerCapabilities";

export default function EngineTab({
  onEngineChange,
}: {
  /** 保存成功后通知父级刷新引擎徽标与 Tab 可见性 */
  onEngineChange?: () => void;
}) {
  const [form] = Form.useForm();
  const [overview, setOverview] = useState<ContainerEngineOverview | null>(
    null,
  );
  const [loading, setLoading] = useState(false);
  const [switching, setSwitching] = useState("");
  const [savingVisible, setSavingVisible] = useState(false);
  const [addOpen, setAddOpen] = useState(false);
  const [capTarget, setCapTarget] = useState<EngineRow | null>(null);
  const [remoteTarget, setRemoteTarget] = useState<RemoteEngineEntry | null>(
    null,
  );
  const capabilities = useContainerCapabilities(
    capTarget?.kind,
    capTarget?.endpoint,
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getContainerEngine();
      setOverview(data);
      form.setFieldsValue({ visible_engines: data.visible_engines ?? [] });
    } catch (err) {
      message.error(reportError(err, "读取容器引擎配置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    void load();
  }, [load]);

  /** 只显示已存在的端点；纳管条目标记来源，决定是否能移除。 */
  const rows = useMemo<EngineRow[]>(() => {
    const managedUsers = new Set(
      (overview?.user_engines ?? []).map((item) => item.endpoint),
    );
    const managedRemote = new Set(
      (overview?.remote_engines ?? []).map((item) => item.endpoint),
    );
    return (overview?.engines ?? [])
      .filter((engine) => engine.exists)
      .map((engine) => ({
        ...engine,
        source: managedRemote.has(engine.endpoint)
          ? "远程"
          : managedUsers.has(engine.endpoint)
            ? "用户级"
            : "本机",
      }));
  }, [overview]);

  /** 切换默认引擎：保留当前「默认显示引擎」配置，不重置列表范围。 */
  const switchTo = useCallback(
    async (row: EngineRow) => {
      setSwitching(row.endpoint);
      try {
        await saveContainerEngine({
          kind: row.kind,
          endpoint: row.endpoint,
          visible_engines: form.getFieldValue("visible_engines") ?? [],
        });
        message.success(`已切换到 ${row.label}`);
        await load();
        onEngineChange?.();
      } catch (err) {
        message.error(reportError(err, "切换引擎失败"));
      } finally {
        setSwitching("");
      }
    },
    [form, load, onEngineChange],
  );

  const saveVisible = useCallback(async () => {
    setSavingVisible(true);
    try {
      const visible = form.getFieldValue("visible_engines") ?? [];
      await saveContainerEngine({
        kind: overview?.kind ?? "docker",
        endpoint: overview?.endpoint ?? "",
        visible_engines: visible,
      });
      message.success("默认显示范围已保存");
      await load();
      onEngineChange?.();
    } catch (err) {
      message.error(reportError(err, "保存显示范围失败"));
    } finally {
      setSavingVisible(false);
    }
  }, [form, load, onEngineChange, overview]);

  const remove = useCallback(
    async (row: EngineRow) => {
      try {
        if (row.source === "远程") {
          await removeRemoteContainerEngine(row.endpoint);
        } else {
          await removeUserContainerEngine(row.endpoint);
        }
        message.success(`已移除 ${row.label} 的纳管`);
        await load();
        onEngineChange?.();
      } catch (err) {
        message.error(reportError(err, "移除引擎失败"));
      }
    },
    [load, onEngineChange],
  );

  return (
    <Card
      loading={loading}
      title="容器引擎"
      extra={
        <Button
          size="small"
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setAddOpen(true)}
        >
          添加引擎
        </Button>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="纳管 Docker、Kiri、Podman、nerdctl 或 LXC 中已经运行的容器"
        description={
          <span>
            Docker / Kiri / Podman 提供 Docker Engine API
            兼容端点，面板沿用同一套 容器、镜像、网络与卷管理界面。nerdctl / LXC
            经面板适配桥接入， 镜像、网络、卷与编排入口按引擎能力自动隐藏。
            切换后立即生效，旧引擎概览缓存同步失效。
          </span>
        }
      />
      {overview?.requires_choice ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="检测到多个容器引擎，请先选择默认引擎"
          description="本机同时存在多个可用引擎且尚未显式选择；在下方列表点击「切换」后容器接口才会开放。"
        />
      ) : null}
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
        style={{ marginBottom: 12 }}
      >
        <EngineDisplaySelect
          candidates={rows}
          currentKind={overview?.kind}
          visible={overview?.visible_engines ?? []}
        />
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Space>
            <Button
              size="small"
              loading={savingVisible}
              onClick={() => void saveVisible()}
            >
              保存显示范围
            </Button>
            <Typography.Text type="secondary">
              留空表示全部引擎；不影响默认执行引擎与单引擎操作
            </Typography.Text>
          </Space>
        </Form.Item>
      </Form>
      <EngineTable
        rows={rows}
        currentEndpoint={overview?.endpoint ?? ""}
        onSwitch={(row) => void switchTo(row)}
        onRemove={(row) => void remove(row)}
        onEditRemote={(row) =>
          setRemoteTarget(
            (overview?.remote_engines ?? []).find(
              (item) => item.endpoint === row.endpoint,
            ) ?? null,
          )
        }
        onCapabilities={setCapTarget}
        switching={switching}
      />
      <EngineCapabilitiesModal
        open={!!capTarget}
        caps={capabilities.caps}
        loading={capabilities.loading}
        onClose={() => setCapTarget(null)}
      />
      <RemoteEngineTLSModal
        entry={remoteTarget}
        onClose={() => setRemoteTarget(null)}
        onSaved={() => void load()}
      />
      <AddEngineModal
        open={addOpen}
        onCancel={() => setAddOpen(false)}
        onAdded={() => void load()}
      />
      <Typography.Paragraph
        type="secondary"
        style={{ marginTop: 12, marginBottom: 0 }}
      >
        优先级：DOCKER_HOST 环境变量 &gt; 此处保存的设置 &gt; config.toml 的
        [container_engine] 默认值。 Kiri 的镜像源与不安全仓库可在「容器管理 →
        配置」Tab 中修改。
      </Typography.Paragraph>
    </Card>
  );
}
