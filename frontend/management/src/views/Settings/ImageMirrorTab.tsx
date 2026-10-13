/**
 * 系统设置 — 镜像站
 * 面板发起的镜像拉取（手动拉取 / 镜像更新 / 编排与容器创建）经此镜像站加速：
 * 保存即生效、无需重启 Docker。地址只填主机（可带端口），协议与路径会被服务端去掉。
 */
import { Alert, Button, Card, Form, Input, Typography } from "antd";
import { CloudServerOutlined, SaveOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getImageMirror, saveImageMirror } from "@/api/image_mirror";
import { reportError } from "@/utils/error";

export default function ImageMirrorTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getImageMirror();
      form.setFieldsValue({ mirror: data.mirror || "" });
    } catch (err) {
      message.error(reportError(err, "读取镜像站配置失败"));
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
      const saved = await saveImageMirror({
        mirror: (values.mirror || "").trim(),
      });
      form.setFieldsValue({ mirror: saved.mirror || "" });
      message.success(saved.mirror ? "镜像站已保存" : "已清除镜像站");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  return (
    <Card loading={loading} title="镜像站">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="仅作用于面板发起的拉取：手动拉取、镜像更新、编排与容器创建的拉取都会经此镜像站，保存后立即生效，不需要重启 Docker。"
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
      >
        <Form.Item
          label="镜像站"
          name="mirror"
          tooltip="只填主机名（可带端口），如 docker.1ms.run；粘贴的 https:// 前缀与结尾斜杠会被自动去掉。留空表示不启用镜像站，拉取直连"
          rules={[{ max: 200, message: "镜像站地址过长（最多 200 字符）" }]}
        >
          <Input
            prefix={<CloudServerOutlined />}
            placeholder="docker.1ms.run 或 https://docker.1ms.run"
            allowClear
          />
        </Form.Item>
        <Form.Item label="拼接示例">
          <Typography.Text type="secondary">
            镜像站配置为 <code>docker.1ms.run</code> 时，拉取
            <code> nginx:1.27 </code>
            实际请求 <code>docker.1ms.run/library/nginx:1.27</code>
            ，完成后自动改回 <code>nginx:1.27</code> 并清理临时标签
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
