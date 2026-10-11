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
  Typography,
} from "antd";
import {
  PoweroffOutlined,
  ReloadOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import {
  getDockerDaemonConfig,
  restartDockerDaemon,
  updateDockerDaemonConfig,
} from "@/api/docker";
import type { DockerDaemonConfig } from "@/types/docker/response";
import { reportError } from "@/utils/error";
import ConfigIPv6Fields from "./ConfigIPv6Fields";

/** 重启 Docker 需要用户逐字输入的确认文案（后端逐字校验） */
const RESTART_CONFIRM_TEXT = "确认重启";

export default function ConfigTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [restartOpen, setRestartOpen] = useState(false);
  const [confirmText, setConfirmText] = useState("");
  const [restarting, setRestarting] = useState(false);

  const load = async () => {
    setLoading(true);
    try {
      const cfg = await getDockerDaemonConfig();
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

  const handleRestart = async () => {
    setRestarting(true);
    try {
      const res = await restartDockerDaemon(confirmText);
      setRestartOpen(false);
      setConfirmText("");
      Modal.success({
        title: "Docker 已重启",
        content: `守护进程已恢复就绪（耗时 ${res.elapsed_seconds} 秒），新配置已生效`,
      });
    } catch (e) {
      reportError(e, "重启 Docker");
    } finally {
      setRestarting(false);
    }
  };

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
            onClick={() => {
              setConfirmText("");
              setRestartOpen(true);
            }}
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
            <Form.Item label="Cgroup Driver" name="cgroup-driver">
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
              label="数据根目录"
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
                </Space>
              }
              name="live-restore"
              valuePropName="checked"
            >
              <Switch />
            </Form.Item>
          </Col>
        </Row>

        <ConfigIPv6Fields />
      </Form>

      <Modal
        title="重启 Docker 守护进程"
        open={restartOpen}
        okText="确认重启"
        okButtonProps={{
          danger: true,
          disabled: confirmText !== RESTART_CONFIRM_TEXT,
          loading: restarting,
        }}
        onOk={handleRestart}
        onCancel={() => setRestartOpen(false)}
        destroyOnHidden
      >
        <p>
          重启将<strong>停止全部运行中的容器</strong>（守护进程开启 Live Restore
          时容器保留），期间容器管理不可用，直到 Docker 恢复就绪。 修改
          daemon.json 配置后需重启才能生效。
        </p>
        <p>
          请输入{" "}
          <Typography.Text strong copyable>
            确认重启
          </Typography.Text>{" "}
          以确认操作：
        </p>
        <Input
          value={confirmText}
          onChange={(e) => setConfirmText(e.target.value)}
          placeholder="确认重启"
          onPressEnter={() => {
            if (confirmText === RESTART_CONFIRM_TEXT) void handleRestart();
          }}
        />
      </Modal>
    </Card>
  );
}
