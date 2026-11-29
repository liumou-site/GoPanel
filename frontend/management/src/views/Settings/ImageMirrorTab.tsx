/**
 * 系统设置 — 镜像站
 * 面板发起的镜像拉取（手动拉取 / 镜像更新 / 编排与容器创建）经镜像池加速：
 * 保存即生效、无需重启 Docker。每行一个站点，只填主机（可带端口），协议与路径会被服务端去掉。
 * 未手动配置时使用「在线且免登录」的自动站点池。
 */
import { Alert, Button, Card, Form, Input, Space, Tag, Typography } from "antd";
import {
  CloudServerOutlined,
  SaveOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getImageMirror, saveImageMirror } from "@/api/image_mirror";
import { reportError } from "@/utils/error";

const { TextArea } = Input;

export default function ImageMirrorTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [autoPool, setAutoPool] = useState(false);

  const applyResult = useCallback(
    (mirrors: string[], custom: boolean) => {
      setAutoPool(!custom);
      form.setFieldsValue({ mirrors: mirrors.join("\n") });
    },
    [form],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getImageMirror();
      applyResult(data.mirrors ?? [], data.custom ?? false);
    } catch (err) {
      message.error(reportError(err, "读取镜像站配置失败"));
    } finally {
      setLoading(false);
    }
  }, [applyResult]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    const mirrors = String(values.mirrors || "")
      .split(/\r?\n/)
      .map((item) => item.trim())
      .filter(Boolean);
    if (mirrors.length > 3) {
      message.error("镜像池最多 3 个站点，请先删除多余行");
      return;
    }
    setSaving(true);
    try {
      const saved = await saveImageMirror({ mirrors });
      applyResult(saved.mirrors ?? [], saved.custom ?? false);
      message.success(
        saved.mirrors?.length
          ? `镜像池已保存（${saved.mirrors.length} 个站点）`
          : "镜像池已清空，拉取直连",
      );
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [applyResult, form]);

  const resetAuto = useCallback(async () => {
    setSaving(true);
    try {
      const saved = await saveImageMirror({ auto: true });
      applyResult(saved.mirrors ?? [], saved.custom ?? false);
      message.success("已恢复自动站点池（在线且免登录）");
    } catch (err) {
      message.error(reportError(err, "恢复失败"));
    } finally {
      setSaving(false);
    }
  }, [applyResult]);

  return (
    <Card loading={loading} title="镜像站">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="仅作用于面板发起的拉取：手动拉取、镜像更新、编排与容器创建的拉取都会经镜像池，保存后立即生效，不需要重启 Docker。"
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
      >
        <Form.Item label="当前模式">
          {autoPool ? (
            <Tag color="cyan">自动站点池（在线且免登录）</Tag>
          ) : (
            <Tag color="green">手动维护的镜像池</Tag>
          )}
        </Form.Item>
        <Form.Item
          label="镜像池"
          name="mirrors"
          tooltip="每行一个站点，只填主机名（可带端口），如 docker.1ms.run；粘贴的 https:// 前缀与结尾斜杠会被自动去掉。最多 3 个，按顺序并行竞速 / 串行兜底"
          extra="每行一个，最多 3 个；顺序即串行兜底的尝试顺序。留空保存表示清空镜像池，拉取直连。"
        >
          <TextArea
            rows={4}
            placeholder={"docker.1ms.run\ndocker.1panel.live"}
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
              icon={<SyncOutlined />}
              loading={saving}
              onClick={resetAuto}
            >
              恢复自动站点池
            </Button>
            <Typography.Text type="secondary">
              <CloudServerOutlined /> 留空保存表示清空镜像池，拉取直连
            </Typography.Text>
          </Space>
        </Form.Item>
      </Form>
    </Card>
  );
}
