/**
 * 系统设置 — 镜像导出
 *
 * 镜像在后台通过 Docker ImageSave 生成 tar，文件默认保留 24 小时；
 * 目录可自定义（绝对路径），导出完成后文件权限收紧为 0400。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Space,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import {
  getImageExportSettings,
  saveImageExportSettings,
} from "@/api/image_export_settings";
import type { ImageExportConfig } from "@/types/manager/settings/image_export";
import { reportError } from "@/utils/error";

const DEFAULT_RETENTION = 24;

export default function ImageExportTab() {
  const [form] = Form.useForm();
  const [config, setConfig] = useState<ImageExportConfig | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getImageExportSettings();
      setConfig(data);
      form.setFieldsValue({
        dir: data.dir,
        retention_hours: data.retention_hours,
      });
    } catch (err) {
      message.error(reportError(err, "读取镜像导出配置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    load();
  }, [load]);

  const save = async (values: { dir?: string; retention_hours?: number }) => {
    setSaving(true);
    try {
      const data = await saveImageExportSettings({
        dir: (values.dir || "").trim(),
        retention_hours: values.retention_hours || DEFAULT_RETENTION,
      });
      setConfig(data);
      form.setFieldsValue({
        dir: data.dir,
        retention_hours: data.retention_hours,
      });
      message.success(data.dir ? "镜像保存路径已保存" : "已恢复默认保存路径");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const reset = async () => {
    setSaving(true);
    try {
      const data = await saveImageExportSettings({
        dir: "",
        retention_hours: DEFAULT_RETENTION,
      });
      setConfig(data);
      form.setFieldsValue({ dir: "", retention_hours: DEFAULT_RETENTION });
      message.success("已恢复默认目录与 24 小时保留");
    } catch (err) {
      message.error(reportError(err, "恢复默认失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card loading={loading} title="镜像导出">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="镜像导出在后台生成 tar 文件，完成后可在任务中心下载。"
        description={
          <span>
            默认目录：
            <Typography.Text code>{config?.default_dir || "-"}</Typography.Text>
            ；默认保留 {DEFAULT_RETENTION} 小时，过期后每{" "}
            {config?.cleanup_interval_minutes || 10}{" "}
            分钟自动清理。导出文件完成后权限为
            0400（只读），目录本身需保持可写。
          </span>
        }
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 4 }}
        wrapperCol={{ span: 14 }}
        onFinish={save}
      >
        <Form.Item
          label="保存目录"
          name="dir"
          tooltip="留空使用默认目录；自定义时必须填写绝对路径（如 /data/gopanel-images），保存时会创建目录并校验可写性"
          extra={`当前生效：${config?.effective_dir || "-"}`}
        >
          <Input
            placeholder={
              config?.default_dir || "/opt/gopanel/data/image-export"
            }
            allowClear
          />
        </Form.Item>
        <Form.Item
          label="保留时长"
          name="retention_hours"
          rules={[
            { required: true, message: "请填写保留时长" },
            {
              type: "number",
              min: 1,
              max: 720,
              message: "保留时长为 1–720 小时",
            },
          ]}
          extra="默认 24 小时；到期后后台清理任务会自动删除本地镜像归档。"
        >
          <InputNumber
            min={1}
            max={720}
            addonAfter="小时"
            style={{ width: 180 }}
          />
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 4, span: 14 }}>
          <Space>
            <Button
              type="primary"
              htmlType="submit"
              icon={<SaveOutlined />}
              loading={saving}
            >
              保存
            </Button>
            <Button icon={<ReloadOutlined />} loading={saving} onClick={reset}>
              恢复默认
            </Button>
          </Space>
        </Form.Item>
      </Form>
    </Card>
  );
}
