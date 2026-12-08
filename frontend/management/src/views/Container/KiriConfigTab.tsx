/**
 * Kiri 引擎配置 Tab：镜像源、不安全仓库与镜像拉取安全策略。
 * 仅在容器引擎为 Kiri 时渲染；Docker 模式下显示的是 daemon.json 配置 Tab。
 * 保存后写入 Kiri daemon 的 ~/.kiri/daemon.json，Kiri 自动热加载，无需重启。
 * 安全策略存面板 KV，只控制拉取失败时是否自动追加 HTTPS→HTTP 跳转主机。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Radio,
  Space,
  Typography,
  message,
} from "antd";
import {
  ReloadOutlined,
  SafetyOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { getKiriConfig, saveKiriConfig } from "@/api/kiri_config";
import type {
  KiriConfig,
  SaveKiriConfigParams,
} from "@/types/container/kiri_config";
import { reportError } from "@/utils/error";

/** 一行一个地址；空行忽略，服务端负责去重与合法性校验。 */
const toLines = (items?: string[]) => (items || []).join("\n");

export default function KiriConfigTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [path, setPath] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const cfg: KiriConfig = await getKiriConfig();
      setPath(cfg.path || "");
      form.setFieldsValue({
        registry_mirrors: toLines(cfg.registry_mirrors),
        insecure_registries: toLines(cfg.insecure_registries),
        security_policy: cfg.security_policy || "strict",
      });
    } catch (err) {
      message.error(reportError(err, "读取 Kiri 配置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    void load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    const payload: SaveKiriConfigParams = {
      registry_mirrors: String(values.registry_mirrors || "")
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean),
      insecure_registries: String(values.insecure_registries || "")
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean),
      security_policy: values.security_policy || "strict",
    };
    setSaving(true);
    try {
      const saved = await saveKiriConfig(payload);
      setPath(saved.path || path);
      form.setFieldsValue({
        registry_mirrors: toLines(saved.registry_mirrors),
        insecure_registries: toLines(saved.insecure_registries),
        security_policy: saved.security_policy || "strict",
      });
      message.success("Kiri 配置已保存并热加载");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form, path]);

  return (
    <Card
      size="small"
      title="Kiri 引擎配置"
      loading={loading}
      extra={
        <Button
          size="small"
          icon={<ReloadOutlined />}
          onClick={() => void load()}
        >
          刷新
        </Button>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="仅作用于当前 Kiri 引擎"
        description={
          <span>
            保存后写入 Kiri daemon 配置并自动热加载，无需重启服务，也不会改动
            Docker 的 daemon.json。
            {path ? (
              <>
                {" "}
                配置文件：<Typography.Text code>{path}</Typography.Text>
              </>
            ) : null}
          </span>
        }
      />
      <Form form={form} layout="vertical">
        <Form.Item
          label="镜像加速源（registry-mirrors）"
          name="registry_mirrors"
          extra="一行一个地址，如 https://docker.1ms.run 或 docker.1ms.run:443；最多 16 条，保存后 Kiri 拉取自动使用"
        >
          <Input.TextArea
            rows={4}
            placeholder={"https://docker.1ms.run\ndocker.m.daocloud.io"}
          />
        </Form.Item>
        <Form.Item
          label="不安全仓库（insecure-registries）"
          name="insecure_registries"
          extra="一行一个仓库地址或私有网段，如 registry.local:5000、10.0.0.0/8；仅这些地址允许明文 HTTP"
        >
          <Input.TextArea
            rows={4}
            placeholder={"registry.local:5000\n10.0.0.0/8"}
          />
        </Form.Item>
        <Form.Item
          label="镜像拉取安全策略"
          name="security_policy"
          extra="Kiri 只有 insecure-registries 一个放宽入口；兼容模式仅在 Kiri 拒绝 HTTPS→HTTP 跳转时，自动把错误中的目标主机加入上方列表并重试一次"
        >
          <Radio.Group>
            <Space direction="vertical" size={8}>
              <Radio value="strict">
                <Space size={6}>
                  <span>严格（默认）</span>
                  <Typography.Text type="secondary">
                    只信任 HTTPS；失败时保持原样并提示，不自动修改配置
                  </Typography.Text>
                </Space>
              </Radio>
              <Radio value="compatible">
                <Space size={6}>
                  <span>兼容（推荐）</span>
                  <Typography.Text type="secondary">
                    自动放行 CCR 等仓库返回的 HTTPS→HTTP 跳转主机
                  </Typography.Text>
                </Space>
              </Radio>
            </Space>
          </Radio.Group>
        </Form.Item>
        <Alert
          type="warning"
          showIcon
          icon={<SafetyOutlined />}
          style={{ marginBottom: 16 }}
          message="兼容模式会修改 daemon.json"
          description="自动追加的跳转主机会出现在上方「不安全仓库」列表；切回严格模式不会自动删除它，如不再需要请手动移除。"
        />
        <Form.Item>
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
              Docker 引擎的配置请切换引擎后在「配置」Tab 修改
            </Typography.Text>
          </Space>
        </Form.Item>
      </Form>
    </Card>
  );
}
