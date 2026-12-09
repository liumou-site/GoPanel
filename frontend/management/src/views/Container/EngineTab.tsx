/**
 * 容器管理 — 引擎
 * 面板所有容器/镜像/网络/卷操作都走这里配置的 Docker Engine API 兼容端点。
 * 默认值来自 config.toml，DOCKER_HOST 环境变量优先级最高。
 * 检测到多个引擎且未显式选择时必须先选择默认引擎，否则容器接口拒绝服务。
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
import { useCallback, useEffect, useMemo, useState } from "react";
import { message } from "antd";
import {
  getContainerEngine,
  probeContainerEngine,
  saveContainerEngine,
} from "@/api/container_engine";
import type {
  ContainerEngineKind,
  ContainerEngineOverview,
  ContainerEngineProbe,
  EngineCandidate,
} from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";
import EngineCandidateList from "./EngineCandidateList";
import EngineDisplaySelect from "./EngineDisplaySelect";
import UserEngineSection from "./UserEngineSection";

const ENDPOINTS: Record<ContainerEngineKind, string> = {
  docker: "unix:///var/run/docker.sock",
  kiri: "unix:///run/kiri/docker.sock",
  podman: "unix:///run/podman/podman.sock",
  nerdctl: "unix:///run/gopanel/nerdctl.sock",
  lxc: "unix:///run/gopanel/lxc.sock",
};

const KIND_OPTIONS = [
  { value: "docker", label: "Docker（原生引擎）" },
  { value: "kiri", label: "Kiri（Docker API 兼容）" },
  { value: "podman", label: "Podman（Docker API 兼容）" },
  { value: "nerdctl", label: "nerdctl（containerd CLI，经面板适配桥）" },
  { value: "lxc", label: "LXC（系统容器，经面板适配桥）" },
];

export default function EngineTab({
  onEngineChange,
}: {
  /** 保存成功后通知父级刷新引擎徽标与 Tab 可见性 */
  onEngineChange?: () => void;
}) {
  const [form] = Form.useForm();
  const watchedEndpoint = Form.useWatch("endpoint", form);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [probing, setProbing] = useState(false);
  const [probe, setProbe] = useState<ContainerEngineProbe | null>(null);
  const [overview, setOverview] = useState<ContainerEngineOverview | null>(
    null,
  );

  /** 只展示本机实际检测到的引擎；当前配置引擎即使已离线也保留为可编辑项。 */
  const detected = useMemo(
    () => (overview?.engines ?? []).filter((engine) => engine.exists),
    [overview],
  );
  const kindOptions = useMemo(() => {
    if (!overview) return KIND_OPTIONS;
    const kinds = new Set<string>(detected.map((engine) => engine.kind));
    if (overview.kind) kinds.add(overview.kind);
    return KIND_OPTIONS.filter((option) => kinds.has(option.value));
  }, [detected, overview]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data: ContainerEngineOverview = await getContainerEngine();
      setOverview(data);
      form.setFieldsValue({
        kind: data.kind || "docker",
        endpoint: data.endpoint || ENDPOINTS.docker,
        visible_engines: data.visible_engines ?? [],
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
      await saveContainerEngine({
        kind: values.kind,
        endpoint: (values.endpoint || "").trim(),
        visible_engines: values.visible_engines ?? [],
      });
      message.success("容器引擎已切换，缓存已刷新");
      setProbe(null);
      await load();
      onEngineChange?.();
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form, load, onEngineChange]);

  const pickCandidate = (candidate: EngineCandidate) => {
    form.setFieldsValue({ kind: candidate.kind, endpoint: candidate.endpoint });
    setProbe(null);
  };

  return (
    <Card loading={loading} title="容器引擎">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="纳管 Docker、Kiri、Podman、nerdctl 或 LXC 中已经运行的容器"
        description={
          <span>
            Docker / Kiri / Podman 提供 Docker Engine API
            兼容端点，面板沿用同一套 容器、镜像、网络与卷管理界面。标准 nerdctl
            本身只有 CLI，面板会在 本机启动一个 Docker API → nerdctl
            适配桥（unix:///run/gopanel/nerdctl.sock），
            上层页面无需区分。切换后旧引擎的概览缓存立即失效；Docker 专属的
            daemon.json 配置与安全重启在其他引擎模式下自动禁用。 标准 LXC
            同样只有 CLI，面板通过 unix:///run/gopanel/lxc.sock
            适配桥纳管已有容器；镜像、网络、卷、编排与创建容器入口会自动隐藏。
          </span>
        }
      />
      {overview?.requires_choice ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="检测到多个容器引擎，请先选择默认引擎"
          description="本机同时存在多个容器引擎且尚未显式选择。为避免操作落到错误的引擎上，容器相关接口暂不可用。请在下方选择默认引擎并保存后继续。"
        />
      ) : null}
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
            options={kindOptions}
            onChange={(kind: ContainerEngineKind) => {
              // 切换引擎类型时同步切换默认 socket，避免保留上一个引擎的端点
              // 造成「连 Docker 却标成 LXC」这类归属串台。
              const candidate = detected.find(
                (item) => item.kind === kind && item.accessible,
              );
              form.setFieldsValue({
                endpoint: candidate?.endpoint || ENDPOINTS[kind],
              });
              setProbe(null);
            }}
          />
        </Form.Item>
        <Form.Item
          label="引擎地址"
          name="endpoint"
          extra="仅支持 unix:///绝对路径 或 tcp://主机:端口"
        >
          <Input
            prefix={<ApiOutlined />}
            placeholder={ENDPOINTS.docker}
            allowClear
          />
        </Form.Item>
        <EngineDisplaySelect
          candidates={detected}
          currentKind={overview?.kind}
          visible={overview?.visible_engines ?? []}
        />
        <Form.Item label="快速选择">
          <Space wrap>
            {detected.map((candidate) => (
              <Button
                key={candidate.endpoint}
                size="small"
                onClick={() => pickCandidate(candidate)}
              >
                {candidate.label} 默认
              </Button>
            ))}
            <Button size="small" onClick={() => void test()} loading={probing}>
              测试连接
            </Button>
          </Space>
        </Form.Item>
        {detected.length ? (
          <Form.Item
            label={`本机引擎（${detected.length}）`}
            extra="只显示本机检测到的引擎，可逐个测试连通性后选用"
          >
            <EngineCandidateList
              candidates={detected}
              activeEndpoint={(watchedEndpoint || "").trim()}
              onPick={pickCandidate}
            />
          </Form.Item>
        ) : (
          <Form.Item label="本机引擎">
            <Typography.Text type="secondary">
              未检测到可用的容器引擎端点，请确认引擎服务已启动或手动填写端点。
            </Typography.Text>
          </Form.Item>
        )}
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
              {overview?.requires_choice ? "选择并保存" : "保存"}
            </Button>
            <Typography.Text type="secondary">
              保存后立即生效，无需重启面板
            </Typography.Text>
          </Space>
        </Form.Item>
      </Form>
      <UserEngineSection
        engines={overview?.user_engines ?? []}
        onChanged={() => void load()}
      />
      <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
        优先级：DOCKER_HOST 环境变量 &gt; 此处保存的设置 &gt; config.toml 的
        [container_engine] 默认值。 Kiri 的镜像源与不安全仓库可在「容器管理 →
        配置」Tab 中修改。
      </Typography.Paragraph>
    </Card>
  );
}
