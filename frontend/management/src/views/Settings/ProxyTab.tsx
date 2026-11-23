/**
 * 系统设置 — 代理地址
 * 配置持久化于 KV（system.http_proxy）：面板对外请求（升级检查/下载、应用商店、
 * AI 对话/平台、Docker registry 探测、SSL 证书签发等）经后端 httpx 统一走代理；
 * 子节点通信与内网服务保持直连。支持 http/https/socks5（可带 user:pass@），
 * 保存后下一个请求即生效（无需重启）。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Space,
  Switch,
  Typography,
} from "antd";
import { ExperimentOutlined, SaveOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  getProxySettings,
  saveProxySettings,
  testProxySettings,
} from "@/api/proxy_settings";
import type { ProxyTestResponse } from "@/types/manager/settings/config_files";
import { reportError } from "@/utils/error";

export default function ProxyTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<ProxyTestResponse | null>(null);
  const enabled = !!Form.useWatch("enabled", form);

  const applySettings = useCallback(
    (res: { enabled: boolean; address: string }) => {
      form.setFieldsValue({
        enabled: !!res.enabled,
        address: res.address || "",
      });
    },
    [form],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      applySettings(await getProxySettings());
    } catch (err) {
      message.error(reportError(err, "读取代理地址配置失败"));
    } finally {
      setLoading(false);
    }
  }, [applySettings]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      const address = (values.address || "").trim();
      applySettings(
        await saveProxySettings({ enabled: !!values.enabled, address }),
      );
      setTestResult(null);
      message.success(values.enabled ? "代理地址已保存并生效" : "已关闭代理");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [applySettings, form]);

  const runTest = useCallback(async () => {
    const values = await form.validateFields();
    const address = (values.address || "").trim();
    if (values.enabled && !address) {
      message.warning("请先填写代理地址");
      return;
    }
    setTesting(true);
    try {
      // 地址留空时由后端按「已保存且启用」的配置测试
      setTestResult(await testProxySettings({ address }));
    } catch (err) {
      message.error(reportError(err, "测试失败"));
    } finally {
      setTesting(false);
    }
  }, [form]);

  return (
    <Card loading={loading} title="代理地址">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="面板的对外请求（升级检查/下载、应用商店、AI 对话、Docker 仓库探测、SSL 证书签发等）经此代理发出；子节点通信、内网服务与数据上报保持直连。保存后下一个请求即生效，无需重启面板。"
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
      >
        <Form.Item
          label="启用代理"
          name="enabled"
          valuePropName="checked"
          tooltip="关闭后按直连出站（未在界面配置时后端回退读取环境变量 GOPANEL_HTTP_PROXY）"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          label="代理地址"
          name="address"
          rules={[
            { required: enabled, message: "启用代理时必须填写代理地址" },
            { max: 200, message: "代理地址过长（最多 200 字符）" },
            {
              pattern: /^[\x21-\x7e]*$/,
              message: "代理地址不能包含空白或控制字符",
            },
          ]}
        >
          <Input
            placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:7890（可带 user:pass@）"
            allowClear
          />
        </Form.Item>
        <Form.Item
          label="协议说明"
          extra="缺省协议时自动按 http:// 处理；socks5 由代理端解析目标主机名（等同 socks5h）"
        >
          <Typography.Text type="secondary">
            常见组合：Clash / V2Ray 的混合端口（http+socks5
            同端口）直接填一个即可； 需要鉴权时写作{" "}
            <code>http://user:pass@1.2.3.4:8080</code>
          </Typography.Text>
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={save}
            >
              保存
            </Button>
            <Button
              icon={<ExperimentOutlined />}
              loading={testing}
              onClick={runTest}
            >
              测试连接
            </Button>
          </Space>
        </Form.Item>
      </Form>
      {testResult && (
        <Alert
          type={testResult.success ? "success" : "error"}
          showIcon
          title={
            testResult.success
              ? `连通正常：HTTP ${testResult.status}（${testResult.latency_ms} ms）`
              : `连接失败：${testResult.error || "未知错误"}`
          }
          description={`经 ${testResult.proxy || "当前生效配置"} 请求 ${testResult.target}`}
        />
      )}
    </Card>
  );
}
