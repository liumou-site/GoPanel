/**
 * 系统设置 — 访问地址
 * 配置面板所在主机 / 域名的访问地址，已安装应用卡片的端口点击后
 * 按「访问地址主机 + 端口」拼接 URL 打开（如 http://192.168.1.10:8080）。
 */
import { Alert, Button, Card, Form, Input, Typography } from "antd";
import { LinkOutlined, SaveOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getAccessSettings, saveAccessSettings } from "@/api/access_settings";
import { reportError } from "@/utils/error";

export default function AccessTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getAccessSettings();
      form.setFieldsValue({ address: data.address });
    } catch (err) {
      message.error(reportError(err, "读取访问地址配置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      await saveAccessSettings({ address: (values.address || "").trim() });
      message.success(values.address ? "访问地址已保存" : "已清除访问地址");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  return (
    <Card loading={loading} title="访问地址">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="用于「已安装应用」卡片端口点击跳转的 URL 拼接：按访问地址的主机与端口组合（如 访问地址 http://192.168.1.10:12395 + 端口 8080 → http://192.168.1.10:8080）。"
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
      >
        <Form.Item
          label="访问地址"
          name="address"
          tooltip="面板所在主机 / 域名的访问地址；协议可缺省（自动补 http://），如 http://192.168.1.10:12395 或 https://panel.example.com；只填协议与主机，不要带路径；留空则使用浏览器当前所在主机"
          rules={[
            { max: 200, message: "访问地址过长（最多 200 字符）" },
            {
              pattern: /^[\x21-\x7e\u4e00-\u9fa5]*$/,
              message: "访问地址不能包含空白或控制字符",
            },
          ]}
        >
          <Input
            prefix={<LinkOutlined />}
            placeholder="http://192.168.1.10:12395 或 https://panel.example.com"
            allowClear
          />
        </Form.Item>
        <Form.Item
          label="拼接示例"
          extra="保存后「已安装应用」卡片端口变为可点击链接，直接打开应用界面"
        >
          <Typography.Text type="secondary">
            例如访问地址配置为 <code>192.168.1.10:12395</code>，应用端口
            <code> 8080 </code> 将跳转到 <code>http://192.168.1.10:8080</code>
          </Typography.Text>
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Button
            type="primary"
            icon={<SaveOutlined />}
            loading={saving}
            onClick={save}
          >
            保存
          </Button>
        </Form.Item>
      </Form>
    </Card>
  );
}
