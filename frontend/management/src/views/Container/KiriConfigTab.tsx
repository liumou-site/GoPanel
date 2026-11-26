/**
 * Kiri 引擎配置 Tab：镜像源与不安全仓库。
 * 仅在容器引擎为 Kiri 时渲染；Docker 模式下显示的是 daemon.json 配置 Tab。
 * 保存后写入 Kiri daemon 的 ~/.kiri/daemon.json，Kiri 自动热加载，无需重启。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Space,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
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
    };
    setSaving(true);
    try {
      const saved = await saveKiriConfig(payload);
      setPath(saved.path || path);
      form.setFieldsValue({
        registry_mirrors: toLines(saved.registry_mirrors),
        insecure_registries: toLines(saved.insecure_registries),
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
