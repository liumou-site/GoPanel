/**
 * 系统设置 — 自定义 DNS
 * 配置持久化于 KV（system.dns），保存即写入 resolv.conf（可逆恢复）。
 * 支持对当前填写的服务器做连通性检测（仅 IPv4）。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Popconfirm,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
} from "antd";
import {
  ExperimentOutlined,
  ReloadOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  getDnsSettings,
  revertDnsSettings,
  saveDnsSettings,
  testDnsSettings,
} from "@/api/dns_settings";
import type {
  DnsState,
  DnsTestResponse,
} from "@/types/manager/settings/config_files";
import { reportError } from "@/utils/error";
import DnsTestResult from "./DnsTestResult";

export default function DnsTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [state, setState] = useState<DnsState | null>(null);
  const [testResult, setTestResult] = useState<DnsTestResponse | null>(null);

  const applyState = useCallback(
    (res: DnsState) => {
      setState(res);
      form.setFieldsValue({
        enabled: !!res.settings.enabled,
        servers: res.settings.servers || [],
      });
    },
    [form],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      applyState(await getDnsSettings());
    } catch (err) {
      message.error(reportError(err, "加载失败"));
    } finally {
      setLoading(false);
    }
  }, [applyState]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      applyState(
        await saveDnsSettings({
          enabled: !!values.enabled,
          servers: values.servers || [],
        }),
      );
      message.success(
        values.enabled ? "已保存并应用" : "已保存并恢复系统默认 DNS",
      );
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [applyState, form]);

  const revert = useCallback(async () => {
    setSaving(true);
    try {
      applyState(await revertDnsSettings());
      message.success("已恢复系统默认 DNS");
    } catch (err) {
      message.error(reportError(err, "恢复失败"));
    } finally {
      setSaving(false);
    }
  }, [applyState]);

  const doTest = useCallback(
    async (servers: string[]) => {
      const domain = (form.getFieldValue("testDomain") || "").trim();
      setTesting(true);
      try {
        setTestResult(await testDnsSettings({ servers, domain }));
      } catch (err) {
        message.error(reportError(err, "检测失败"));
      } finally {
        setTesting(false);
      }
    },
    [form],
  );

  const liveEnabled = !!Form.useWatch("enabled", form);

  const runTest = useCallback(async () => {
    if (!liveEnabled) {
      // 关闭自定义 DNS：使用系统默认 DNS 检测
      await doTest([]);
      return;
    }
    const values = await form.validateFields();
    const servers: string[] = values.servers || [];
    if (servers.length === 0) {
      message.warning("请先填写 DNS 服务器地址");
      return;
    }
    await doTest(servers);
  }, [doTest, form, liveEnabled]);

  const enabled = !!state?.settings.enabled;
  const current = state?.current_nameservers || [];

  return (
    <Card loading={loading} title="自定义 DNS">
      {(state?.warnings || []).map((warning) => (
        <Alert
          key={warning}
          type="warning"
          showIcon
          message={warning}
          style={{ marginBottom: 16 }}
        />
      ))}
      <Alert
        type={state?.applied ? "success" : "info"}
        showIcon
        style={{ marginBottom: 16 }}
        message={
          state?.applied
            ? `自定义 DNS 已应用到系统（${state.path}）`
            : enabled
              ? "配置已保存，尚未应用到系统，保存后立即生效"
              : "当前使用系统默认 DNS"
        }
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
        initialValues={{ testDomain: "www.baidu.com" }}
      >
        <Form.Item
          label="启用自定义 DNS"
          name="enabled"
          valuePropName="checked"
          tooltip="开启后使用下方 DNS 服务器地址，关闭则恢复系统默认解析"
        >
          <Switch />
        </Form.Item>
        {liveEnabled && (
          <Form.Item
            label="DNS 服务器"
            name="servers"
            tooltip="仅支持 IPv4 地址，回车确认，最多 5 个；保存后立即写入系统解析配置"
          >
            <Select
              mode="tags"
              tokenSeparators={[",", " ", ";"]}
              placeholder="如 8.8.8.8、223.5.5.5、114.114.114.114，回车确认"
            />
          </Form.Item>
        )}
        <Form.Item
          label="检测域名"
          name="testDomain"
          tooltip="对填写的服务器发起该域名的 A 记录查询以验证连通性；留空则使用默认 www.baidu.com"
        >
          <Input placeholder="www.baidu.com" allowClear />
        </Form.Item>
        <Form.Item label="当前生效">
          {current.length > 0 ? (
            <Space wrap>
              {current.map((ns) => (
                <Tag key={ns} color="blue">
                  {ns}
                </Tag>
              ))}
            </Space>
          ) : (
            <Typography.Text type="secondary">
              未检测到 nameserver
            </Typography.Text>
          )}
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={save}
            >
              保存并应用
            </Button>
            <Button
              icon={<ExperimentOutlined />}
              loading={testing}
              onClick={runTest}
            >
              测试连通性
            </Button>
            <Popconfirm
              title="恢复系统默认 DNS？"
              description="将移除自定义 DNS 并还原原解析配置"
              okText="确认"
              cancelText="取消"
              onConfirm={revert}
            >
              <Button icon={<ReloadOutlined />} loading={saving}>
                恢复系统默认
              </Button>
            </Popconfirm>
          </Space>
        </Form.Item>
      </Form>
      {testResult && <DnsTestResult result={testResult} />}
    </Card>
  );
}
