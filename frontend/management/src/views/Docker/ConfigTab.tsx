/** Docker 配置 Tab：daemon.json 编辑（镜像加速 / cgroup driver / 日志切割等）+ 守护进程重启 */
import { useEffect, useState } from "react";
import {
  Button,
  Card,
  Col,
  Collapse,
  Divider,
  Form,
  Input,
  InputNumber,
  Modal,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Tooltip,
} from "antd";
import {
  PoweroffOutlined,
  ReloadOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import {
  getDockerDaemonConfig,
  getDockerDaemonStatus,
  updateDockerDaemonConfig,
} from "@/api/docker";
import type { DockerDaemonStatus } from "@/types/docker/response";
import { reportError } from "@/utils/error";
import ConfigIPv6Fields from "./ConfigIPv6Fields";
import DaemonRestartModal from "./DaemonRestartModal";
import DaemonStatusAlert from "./DaemonStatusAlert";
import DaemonVersionAlert from "./DaemonVersionAlert";
import DaemonStatusTable from "./DaemonStatusTable";
import DaemonStatusTag from "./DaemonStatusTag";
import ConfigRuntimeFields from "./ConfigRuntimeFields";
import MirrorSourcesCard from "./MirrorSourcesCard";
import {
  STATUS_TABLE_NOTE,
  buildSavePayload,
  mirrorsRule,
} from "./daemonConfigForm";
import { itemTip } from "./daemonItemMeta";

export default function ConfigTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [restartOpen, setRestartOpen] = useState(false);
  const [status, setStatus] = useState<DockerDaemonStatus | null>(null);

  /** 取指定配置项的生效状态（无数据时返回 undefined，标签不渲染） */
  const itemOf = (key: string) => status?.items?.find((it) => it.key === key);

  const load = async () => {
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
    load();
  }, []);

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
      Modal.success({
        title: "配置已保存",
        content: "需重启 Docker 守护进程后生效（systemctl restart docker）",
      });
    } catch (e) {
      reportError(e, "保存 Docker 配置");
    } finally {
      setSaving(false);
    }
  };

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

      {/* 镜像加速源：自动获取可用加速地址，一键应用为面板加速 / 系统加速 */}
      <MirrorSourcesCard onApplied={() => void load()} />

      <Divider orientation="horizontal" plain>
        常用配置
      </Divider>

      <Form form={form} layout="vertical" style={{ maxWidth: 720 }}>
        <Form.Item
          label="镜像加速"
          name="registry-mirrors"
          tooltip={itemTip("registry-mirrors")}
          rules={[{ validator: mirrorsRule }]}
        >
          <Input.TextArea
            rows={4}
            placeholder={"https://docker.1ms.run\nhttps://docker.1panel.live"}
          />
        </Form.Item>

        <Row gutter={16}>
          <Col span={12}>
            <Form.Item
              label={
                <Space>
                  Cgroup Driver
                  <DaemonStatusTag item={itemOf("cgroup-driver")} />
                </Space>
              }
              name="cgroup-driver"
              tooltip={itemTip("cgroup-driver")}
            >
              <Select
                options={[
                  { value: "systemd", label: "systemd" },
                  { value: "cgroupfs", label: "cgroupfs" },
                ]}
              />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={16}>
          <Col span={12}>
            <Form.Item
              label="日志单文件大小"
              name="log-max-size"
              tooltip={itemTip("log-max-size")}
            >
              <Input placeholder="10m" />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item
              label="日志保留份数"
              name="log-max-file"
              tooltip={itemTip("log-max-file")}
            >
              <InputNumber min={1} max={100} style={{ width: "100%" }} />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={16}>
          <Col span={12}>
            <Form.Item
              label={
                <Space>
                  iptables
                  <Tag>自动配置防火墙规则</Tag>
                  {status?.firewall_backend ? (
                    <Tooltip
                      title={`引擎当前使用的防火墙后端：${status.firewall_backend}`}
                    >
                      <Tag color="blue">{status.firewall_backend}</Tag>
                    </Tooltip>
                  ) : null}
                </Space>
              }
              name="iptables"
              valuePropName="checked"
              tooltip={itemTip("iptables")}
            >
              <Switch />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item
              label={
                <Space>
                  Live Restore
                  <DaemonStatusTag item={itemOf("live-restore")} />
                </Space>
              }
              name="live-restore"
              valuePropName="checked"
              tooltip={itemTip("live-restore")}
            >
              <Switch />
            </Form.Item>
          </Col>
        </Row>

        <ConfigIPv6Fields status={status} />

        {/*
          高级配置默认收起：存储驱动 / 地址池 / ulimit 这些改错会让 Docker
          起不来的项，不该和「日志保留几份」平铺在同一个视野里。收起不是隐藏 ——
          标题上直接写明「改错会让 Docker 起不来」，要用的人一眼找得到。
        */}
        <Collapse
          ghost
          style={{ marginTop: 8 }}
          items={[
            {
              key: "advanced",
              label: "高级配置（存储驱动 / 地址池 / 资源限制）",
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
