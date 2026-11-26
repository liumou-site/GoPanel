/**
 * 系统设置 — 容器引擎
 * 面板所有容器/镜像/网络/卷操作都走这里配置的 Docker Engine API 兼容端点。
 * 默认值来自 config.toml，DOCKER_HOST 环境变量优先级最高。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Select,
  Space,
  Typography,
} from "antd";
import { ApiOutlined, SaveOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  getContainerEngine,
  probeContainerEngine,
  saveContainerEngine,
} from "@/api/container_engine";
import type {
  ContainerEngineProbe,
  ContainerEngineSettings,
} from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";

const DOCKER_ENDPOINT = "unix:///var/run/docker.sock";
const KIRI_ENDPOINT = "unix:///run/kiri/docker.sock";

export default function ContainerEngineTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [probing, setProbing] = useState(false);
  const [probe, setProbe] = useState<ContainerEngineProbe | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data: ContainerEngineSettings = await getContainerEngine();
      form.setFieldsValue({
        kind: data.kind || "docker",
        endpoint: data.endpoint || DOCKER_ENDPOINT,
      });
    } catch (err) {
      message.error(reportError(err, "读取容器引擎配置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    void load();
  }, [load]);

  const test = useCallback(async () => {
    const values = await form.validateFields(["kind", "endpoint"]);
    setProbing(true);
    try {
      const result = await probeContainerEngine({
        kind: values.kind,
        endpoint: (values.endpoint || "").trim(),
      });
      setProbe(result);
    } catch (err) {
      message.error(reportError(err, "测试连接失败"));
    } finally {
      setProbing(false);
    }
  }, [form]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      const saved = await saveContainerEngine({
        kind: values.kind,
        endpoint: (values.endpoint || "").trim(),
      });
      form.setFieldsValue({ kind: saved.kind, endpoint: saved.endpoint });
      message.success("容器引擎已切换，缓存已刷新");
      setProbe(null);
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  const choose = (kind: "docker" | "kiri") => {
    form.setFieldsValue({
      kind,
      endpoint: kind === "kiri" ? KIRI_ENDPOINT : DOCKER_ENDPOINT,
    });
    setProbe(null);
  };

  return (
    <Card loading={loading} title="容器引擎">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="纳管 Docker 或 Kiri 中已经运行的容器"
        description={
          <span>
            Kiri 提供 Docker Engine API
            兼容端点，面板沿用同一套容器、镜像、网络与卷管理界面。
            切换后旧引擎的概览缓存立即失效；Docker 专属的 daemon.json
            配置与安全重启在 Kiri 模式下自动禁用。
          </span>
        }
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
      >
        <Form.Item
          label="引擎类型"
          name="kind"
          rules={[{ required: true, message: "请选择引擎类型" }]}
        >
          <Select
            options={[
              { value: "docker", label: "Docker（原生引擎）" },
              { value: "kiri", label: "Kiri（Docker API 兼容）" },
            ]}
          />
        </Form.Item>
        <Form.Item
          label="引擎地址"
          name="endpoint"
          extra="仅支持 unix:///绝对路径 或 tcp://主机:端口"
        >
          <Input
            prefix={<ApiOutlined />}
            placeholder={DOCKER_ENDPOINT}
            allowClear
          />
        </Form.Item>
        <Form.Item label="快速选择">
          <Space wrap>
            <Button size="small" onClick={() => choose("docker")}>
              Docker 默认
            </Button>
            <Button size="small" onClick={() => choose("kiri")}>
              Kiri 默认
            </Button>
            <Button size="small" onClick={() => void test()} loading={probing}>
              测试连接
            </Button>
          </Space>
        </Form.Item>
        {probe ? (
          <Form.Item label="探测结果">
            <Alert
              type={probe.reachable ? "success" : "error"}
              showIcon
              message={
                probe.reachable
                  ? `连接成功：${probe.kind || "未知引擎"} ${probe.version || ""} ${probe.api_version ? `(API ${probe.api_version})` : ""}`
                  : `连接失败：${probe.message || "未知原因"}`
              }
              description={
                <Typography.Text type="secondary">
                  {probe.endpoint}
                </Typography.Text>
              }
            />
          </Form.Item>
        ) : null}
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={() => void save()}
            >
              保存
            </Button>
            <Typography.Text type="secondary">
              保存后立即生效，无需重启面板
            </Typography.Text>
          </Space>
        </Form.Item>
      </Form>
      <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
        优先级：DOCKER_HOST 环境变量 &gt; 此处保存的设置 &gt; config.toml 的
        [container_engine] 默认值。 Kiri 的镜像源与不安全仓库可在「容器管理 →
        配置」Tab 中修改。
      </Typography.Paragraph>
    </Card>
  );
}
