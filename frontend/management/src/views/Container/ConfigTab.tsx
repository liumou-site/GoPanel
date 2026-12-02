/** Docker 配置 Tab：daemon.json 编辑（镜像加速 / cgroup driver / 日志切割等）+ 守护进程重启 */
import { useEffect, useState } from "react";
import { Alert, Button, Card, Collapse, Divider, Form, Space } from "antd";
import {
  PoweroffOutlined,
  ReloadOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import {
  getDockerDaemonConfig,
  getDockerDaemonStatus,
  updateDockerDaemonConfig,
} from "@/api/container";
import type { DockerDaemonStatus } from "@/types/container/response";
import { reportError } from "@/utils/error";
import { appModal } from "@/utils/themeModal";
import ConfigCommonFields from "./ConfigCommonFields";
import ConfigIPv6Fields from "./ConfigIPv6Fields";
import ConfigRuntimeFields from "./ConfigRuntimeFields";
import DaemonRestartModal from "./DaemonRestartModal";
import DaemonStatusAlert from "./DaemonStatusAlert";
import DaemonStatusTable from "./DaemonStatusTable";
import DaemonVersionAlert from "./DaemonVersionAlert";
import { STATUS_TABLE_NOTE, buildSavePayload } from "./daemonConfigForm";

export default function ConfigTab({
  dockerOnly = true,
}: {
  dockerOnly?: boolean;
}) {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [restartOpen, setRestartOpen] = useState(false);
  const [status, setStatus] = useState<DockerDaemonStatus | null>(null);

  const load = async () => {
    if (!dockerOnly) {
      setLoading(false);
      return;
    }
    setLoading(true);
    try {
      const [cfg, st] = await Promise.all([
        getDockerDaemonConfig(),
        // 状态读不到不阻塞配置页：引擎不可达时给 null，开关照常可读
        getDockerDaemonStatus().catch(() => null),
      ]);
      setStatus(st);
      form.setFieldsValue({
        "registry-mirrors": cfg["registry-mirrors"]?.join("\n") || "",
        "cgroup-driver": cfg["cgroup-driver"] || "systemd",
        iptables: cfg.iptables !== false,
        "live-restore": cfg["live-restore"] === true,
        "log-max-size": cfg["log-max-size"] || "10m",
        "log-max-file": cfg["log-max-file"] || 3,
        "data-root": cfg["data-root"] || "",
        ipv6: cfg.ipv6 === true,
        "enable-ipv6": cfg["enable-ipv6"] === true,
        ip6tables: cfg.ip6tables === true,
        "fixed-cidr-v6": cfg["fixed-cidr-v6"] || "",
        experimental: cfg.experimental === true,
        // 存储 / 网络 / 并发 / ulimit：留空表示「不写进 daemon.json」
        "storage-driver": cfg["storage-driver"] || undefined,
        "default-address-pool": cfg["default-address-pool"] || "",
        "default-address-pool-size":
          cfg["default-address-pool-size"] || undefined,
        bip: cfg.bip || "",
        "max-concurrent-downloads":
          cfg["max-concurrent-downloads"] || undefined,
        "max-concurrent-uploads": cfg["max-concurrent-uploads"] || undefined,
        "ulimit-nofile": cfg["default-ulimits"]?.nofile || "",
        "ulimit-nproc": cfg["default-ulimits"]?.nproc || "",
      });
    } catch (e) {
      reportError(e, "读取 Docker 配置");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, [dockerOnly]);

  const handleSave = async () => {
    // 校验不通过时**不提交**：互斥项（地址池 vs bip）、非法镜像加速地址
    // 都在这里被拦下，错误直接标在对应字段上（antd 已渲染，这里只需中止）。
    let values: Parameters<typeof buildSavePayload>[0];
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    const payload = buildSavePayload(values);
    setSaving(true);
    try {
      await updateDockerDaemonConfig(payload);
      appModal().success({
        title: "配置已保存",
        content: "需重启 Docker 守护进程后生效（systemctl restart docker）",
      });
    } catch (e) {
      reportError(e, "保存 Docker 配置");
    } finally {
      setSaving(false);
    }
  };

  if (!dockerOnly) {
    return (
      <Card size="small" title="引擎配置">
        <Alert
          type="info"
          showIcon
          message="当前引擎不是 Docker，daemon.json 配置不可用"
          description="Kiri / Podman / nerdctl 不读取 Docker 的 /etc/docker/daemon.json。请在「引擎」Tab 或对应的引擎配置入口修改镜像源；Kiri 可在其「配置」Tab 内保存并热加载。"
        />
      </Card>
    );
  }

  return (
    <Card
      size="small"
      title="Docker 守护进程配置"
      loading={loading}
      extra={
        <Space>
          <Button size="small" icon={<ReloadOutlined />} onClick={load}>
            刷新
          </Button>
          <Button
            size="small"
            danger
            icon={<PoweroffOutlined />}
            onClick={() => setRestartOpen(true)}
          >
            重启 Docker
          </Button>
          <Button
            size="small"
            type="primary"
            icon={<SaveOutlined />}
            loading={saving}
            onClick={handleSave}
          >
            保存
          </Button>
        </Space>
      }
    >
      <DaemonVersionAlert status={status} />

      <DaemonStatusAlert status={status} />

      <DaemonStatusTable
        items={status?.items ?? []}
        note={status ? STATUS_TABLE_NOTE : undefined}
      />

      <Divider orientation="horizontal" plain>
        常用配置
      </Divider>

      {/*
        表单不再限宽：字段由 configGrid.ts 的响应式栅格排布（宽屏三列 / 中屏
        两列 / 窄屏单列），与上方状态表同宽，右侧不留空带。
      */}
      <Form form={form} layout="vertical">
        <ConfigCommonFields status={status} />

        <ConfigIPv6Fields status={status} />

        {/*
          高级配置默认收起：存储驱动 / 地址池 / ulimit 这些改错会让 Docker
          起不来的项，不该和「日志保留几份」平铺在同一个视野里。收起不是隐藏 ——
          标题上直接写明「改错会让 Docker 起不来」，要用的人一眼找得到。

          forceRender：面板收起时字段也要挂在表单上。否则没展开过就点保存，
          validateFields() 拿不到这批字段，值为空会被后端当成「删掉这些键」，
          一次保存就把用户既有的 data-root / 地址池抹掉。
        */}
        <Collapse
          ghost
          style={{ marginTop: 8 }}
          items={[
            {
              key: "advanced",
              label: "高级配置（存储驱动 / 地址池 / 资源限制）",
              forceRender: true,
              children: <ConfigRuntimeFields status={status} />,
            },
          ]}
        />
      </Form>

      <DaemonRestartModal
        open={restartOpen}
        onCancel={() => setRestartOpen(false)}
        onRestarted={() => {
          // 重启后重新拉取实际生效状态，让「待重启」标签及时翻成「已生效」。
          // 弹窗保持打开：结果（步骤 / 日志 / 报告）就在弹窗里，关不关由用户决定
          void load();
        }}
      />
    </Card>
  );
}
