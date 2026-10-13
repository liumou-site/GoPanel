/** Docker 配置 Tab：daemon.json 编辑（镜像加速 / cgroup driver / 日志切割等）+ 守护进程重启 */
import { useEffect, useState } from "react";
import {
  Button,
  Card,
  Col,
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
import type {
  DockerDaemonConfig,
  DockerDaemonStatus,
} from "@/types/docker/response";
import { reportError } from "@/utils/error";
import ConfigIPv6Fields from "./ConfigIPv6Fields";
import DaemonRestartModal from "./DaemonRestartModal";
import DaemonStatusAlert from "./DaemonStatusAlert";
import DaemonStatusTag from "./DaemonStatusTag";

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
    const values = await form.validateFields();
    const payload: DockerDaemonConfig = {
      "registry-mirrors": values["registry-mirrors"]
        ? String(values["registry-mirrors"])
            .split("\n")
            .map((s: string) => s.trim())
            .filter(Boolean)
        : [],
      "cgroup-driver": values["cgroup-driver"],
      iptables: values.iptables,
      "live-restore": values["live-restore"],
      "log-max-size": values["log-max-size"],
      "log-max-file": values["log-max-file"],
      "data-root": values["data-root"] || undefined,
      ipv6: values.ipv6,
      // 未开启 IPv6 时这两个字段没有意义，后端也会丢弃：这里显式收口
      "enable-ipv6": values.ipv6 && values["enable-ipv6"],
      ip6tables: values.ipv6 && values.ip6tables,
      "fixed-cidr-v6": values.ipv6
        ? values["fixed-cidr-v6"] || undefined
        : undefined,
      experimental: values.experimental,
    };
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
      <DaemonStatusAlert status={status} />

      <Form form={form} layout="vertical" style={{ maxWidth: 720 }}>
        <Form.Item
          label="镜像加速"
          name="registry-mirrors"
          tooltip="每行一个加速 URL，留空则取消镜像加速"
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
            >
              <Select
                options={[
                  { value: "systemd", label: "systemd" },
                  { value: "cgroupfs", label: "cgroupfs" },
                ]}
              />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item
              label={
                <Space>
                  数据根目录
                  <DaemonStatusTag item={itemOf("data-root")} />
                </Space>
              }
              name="data-root"
              tooltip="Docker 数据存储路径"
            >
              <Input placeholder="/var/lib/docker" />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={16}>
          <Col span={12}>
            <Form.Item label="日志单文件大小" name="log-max-size">
              <Input placeholder="10m" />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item label="日志保留份数" name="log-max-file">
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
            >
              <Switch />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item
              label={
                <Space>
                  Live Restore
                  <Tooltip title="Docker 守护进程崩溃时保留运行容器">
                    ？
                  </Tooltip>
                  <DaemonStatusTag item={itemOf("live-restore")} />
                </Space>
              }
              name="live-restore"
              valuePropName="checked"
            >
              <Switch />
            </Form.Item>
          </Col>
        </Row>

        <ConfigIPv6Fields status={status} />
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
