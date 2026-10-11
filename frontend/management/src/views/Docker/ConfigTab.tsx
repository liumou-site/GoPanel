/** Docker 配置 Tab：daemon.json 编辑（镜像加速 / cgroup driver / 日志切割等）+ 守护进程重启 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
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
import { isIPv6 } from "@/utils/netLiteral";

/** 重启 Docker 需要用户逐字输入的确认文案（后端逐字校验） */
const RESTART_CONFIRM_TEXT = "确认重启";

export default function ConfigTab() {
  const [form] = Form.useForm();
  // IPv6 打开后其附属开关才有意义：关闭时统一置灰并随保存清掉
  const ipv6 = Form.useWatch("ipv6", form);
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

        <Divider orientation="horizontal" plain>
          IPv6
        </Divider>
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message="开启后需重启 Docker 才生效"
          description="daemon 启用 IPv6 后，面板里新建的网络才能启用 IPv6 地址族。地址池建议用 ULA 私网段（如 fd00:abcd::/64），无需向运营商申请；关闭 IPv6 时会一并清除地址池与 ip6tables 配置。"
        />
        <Row gutter={16}>
          <Col span={8}>
            <Form.Item
              label="启用 IPv6"
              name="ipv6"
              valuePropName="checked"
              tooltip="对应 daemon.json 的 ipv6"
            >
              <Switch />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item
              label="新建网络默认 IPv6"
              name="enable-ipv6"
              valuePropName="checked"
              tooltip="对应 enable-ipv6；不勾选时跟随上面的开关"
            >
              <Switch disabled={!ipv6} />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item
              label="ip6tables"
              name="ip6tables"
              valuePropName="checked"
              tooltip="用 ip6tables 下发 IPv6 的 NAT 与网络隔离规则"
            >
              <Switch disabled={!ipv6} />
            </Form.Item>
          </Col>
        </Row>
        <Row gutter={16}>
          <Col span={12}>
            <Form.Item
              label="IPv6 地址池"
              name="fixed-cidr-v6"
              tooltip="固定分配给默认 bridge 网络的 IPv6 网段"
              rules={[
                {
                  validator: (_rule, value: string | undefined) => {
                    const text = (value ?? "").trim();
                    if (!text || !ipv6) return Promise.resolve();
                    const [addr, bits] = text.split("/");
                    if (
                      !isIPv6(addr) ||
                      Number(bits) < 0 ||
                      Number(bits) > 128
                    ) {
                      return Promise.reject(
                        new Error(
                          "请输入合法的 IPv6 网段，例如 fd00:abcd::/64",
                        ),
                      );
                    }
                    return Promise.resolve();
                  },
                },
              ]}
            >
              <Input
                placeholder="fd00:abcd::/64"
                disabled={!ipv6}
                className="pm-mono"
              />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item
              label="试验特性"
              name="experimental"
              valuePropName="checked"
              tooltip="对应 daemon.json 的 experimental，部分 IPv6 能力需要它"
            >
              <Switch />
            </Form.Item>
          </Col>
        </Row>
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
