/** 扫描设置：开关、上传扫描、隔离策略、定时扫描与引擎地址 */

import { useEffect } from "react";
import {
  Button,
  Card,
  Col,
  Form,
  Input,
  InputNumber,
  Row,
  Select,
  Switch,
} from "antd";
import type { useVirus } from "@/hooks/useVirus";
import type { VirusSettings } from "@/types/manager/virus";

type VirusApi = ReturnType<typeof useVirus>;

const onOff = (v: string) => v === "on";

export default function SettingsTab({ virus }: { virus: VirusApi }) {
  const [form] = Form.useForm<VirusSettings>();
  const settings = virus.settings;

  useEffect(() => {
    if (settings) {
      form.setFieldsValue(settings);
    }
  }, [form, settings]);

  const submit = async (values: VirusSettings) => {
    const ok = await virus.saveSettings(values);
    if (ok) {
      await virus.load();
    }
  };

  if (!settings) {
    return null;
  }

  return (
    <Form<VirusSettings>
      form={form}
      layout="vertical"
      disabled={virus.acting}
      initialValues={settings}
      onFinish={(values) => void submit(values)}
    >
      <Card size="small" title="防护开关" style={{ marginBottom: 12 }}>
        <Row gutter={24}>
          <Col span={8}>
            <Form.Item
              name="enabled"
              label="启用病毒扫描模块"
              valuePropName="checked"
              getValueProps={(v: string) => ({ checked: onOff(v) })}
              normalize={(v: boolean) => (v ? "on" : "off")}
              extra="关闭后上传扫描与定时扫描都不再执行，已隔离文件保留"
            >
              <Switch />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item
              name="upload_scan"
              label="上传即时扫描"
              valuePropName="checked"
              getValueProps={(v: string) => ({ checked: onOff(v) })}
              normalize={(v: boolean) => (v ? "on" : "off")}
              extra="文件先落临时文件，扫描通过后再落到目标位置"
            >
              <Switch />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item
              name="quarantine"
              label="命中自动隔离"
              valuePropName="checked"
              getValueProps={(v: string) => ({ checked: onOff(v) })}
              normalize={(v: boolean) => (v ? "on" : "off")}
              extra="关闭后只记录命中，不改动原文件"
            >
              <Switch />
            </Form.Item>
          </Col>
        </Row>
      </Card>

      <Card size="small" title="扫描策略" style={{ marginBottom: 12 }}>
        <Row gutter={24}>
          <Col span={6}>
            <Form.Item
              name="max_file_mb"
              label="单文件上限（MB）"
              rules={[{ required: true, message: "请填写单文件上限" }]}
              extra="受 clamd StreamMaxLength 限制，建议不超过 20MB"
            >
              <InputNumber min={1} max={2048} style={{ width: "100%" }} />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item
              name="oversize_policy"
              label="超限文件策略"
              rules={[{ required: true, message: "请选择超限策略" }]}
            >
              <Select
                options={[
                  { value: "skip", label: "跳过并计入跳过数" },
                  { value: "reject", label: "拒绝上传 / 扫描失败" },
                ]}
              />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item
              name="concurrency"
              label="并发线程"
              rules={[{ required: true, message: "请填写并发数" }]}
              extra="1-8，越高越吃 CPU"
            >
              <InputNumber min={1} max={8} style={{ width: "100%" }} />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item
              name="scan_time"
              label="定时扫描时间"
              rules={[
                { required: true, message: "请填写定时扫描时间" },
                { pattern: /^([01]\d|2[0-3]):[0-5]\d$/, message: "格式 HH:MM" },
              ]}
            >
              <Input placeholder="03:30" />
            </Form.Item>
          </Col>
        </Row>
        <Row gutter={24}>
          <Col span={12}>
            <Form.Item
              name="scan_path"
              label="定时扫描目录"
              rules={[
                {
                  validator: (_, v: string) =>
                    !v || v.startsWith("/")
                      ? Promise.resolve()
                      : Promise.reject(new Error("必须是绝对路径")),
                },
              ]}
              extra="必须是绝对路径，例如 /www；开启定时扫描时必填"
            >
              <Input placeholder="/www" />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item
              name="schedule_enabled"
              label="启用定时扫描"
              valuePropName="checked"
              getValueProps={(v: string) => ({ checked: onOff(v) })}
              normalize={(v: boolean) => (v ? "on" : "off")}
            >
              <Switch />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item
              name="engine_address"
              label="远端引擎地址"
              extra="留空自动识别：优先商店 ClamAV 应用，其次本机 clamd socket"
            >
              <Input placeholder="tcp://10.0.0.2:3310" allowClear />
            </Form.Item>
          </Col>
        </Row>
      </Card>

      <Button type="primary" htmlType="submit">
        保存设置
      </Button>
    </Form>
  );
}
