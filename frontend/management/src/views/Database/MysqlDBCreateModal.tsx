/** MySQL 建库弹窗：库名/字符集/排序规则 + 可选同时创建账号 */
import PasswordField from "@/components/PasswordField";
import { reportError } from "@/utils/error";
import { useEffect, useRef, useState } from "react";
import type { FormInstance } from "antd";
import { Form, Input, Modal, Select, Space, message } from "antd";
import { createMysqlDB, getMysqlFormats } from "@/api/database_mysql";
import type { FormatCollation } from "@/types/database/response_engines";

export default function MysqlDBCreateModal({
  instance,
  open,
  form,
  onCancel,
  onDone,
}: {
  instance: string;
  open: boolean;
  /** 表单实例（由页面创建并传入；规范：Form 弹窗不自建 form） */
  form: FormInstance;
  onCancel: () => void;
  onDone: () => void;
}) {
  const [saving, setSaving] = useState(false);
  const [formats, setFormats] = useState<FormatCollation[]>([]);
  // 关闭即卸载表单：异步回填只在弹窗仍打开时生效
  const aliveRef = useRef(false);

  useEffect(() => {
    aliveRef.current = open;
    if (!open) return;
    form.resetFields();
    form.setFieldsValue({
      database: instance,
      format: "utf8mb4",
      permission: "%",
    });
    getMysqlFormats(instance)
      .then((rows) => {
        if (aliveRef.current) setFormats(rows);
      })
      .catch((err) => {
        if (aliveRef.current) message.error(reportError(err, "加载字符集失败"));
      });
  }, [open, instance, form]);

  const submit = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      await createMysqlDB(v);
      message.success("建库成功");
      onCancel();
      onDone();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "建库失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={`新建数据库 - ${instance}`}
      open={open}
      onCancel={onCancel}
      onOk={submit}
      confirmLoading={saving}
      width={520}
      forceRender={false}
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        <Form.Item name="database" hidden>
          <Input />
        </Form.Item>
        <Form.Item
          name="name"
          label="库名"
          rules={[{ required: true, message: "请输入库名" }]}
        >
          <Input />
        </Form.Item>
        <Space size={12} style={{ display: "flex" }}>
          <Form.Item name="format" label="字符集" rules={[{ required: true }]}>
            <Select
              style={{ width: 180 }}
              options={formats.map((f) => ({
                value: f.format,
                label: f.format,
              }))}
            />
          </Form.Item>
          <Form.Item noStyle shouldUpdate>
            {({ getFieldValue }) => {
              const fmt = getFieldValue("format");
              const collations =
                formats.find((f) => f.format === fmt)?.collations ?? [];
              return (
                <Form.Item
                  name="collation"
                  label="排序规则"
                  style={{ width: 200 }}
                >
                  <Select
                    allowClear
                    options={collations.map((c) => ({ value: c, label: c }))}
                  />
                </Form.Item>
              );
            }}
          </Form.Item>
        </Space>
        <Form.Item name="username" label="同时创建账号（可选）">
          <Input placeholder="留空则仅建库" />
        </Form.Item>
        <Form.Item noStyle shouldUpdate={(a, b) => a.username !== b.username}>
          {({ getFieldValue }) =>
            getFieldValue("username") ? (
              <Space size={12} style={{ display: "flex" }}>
                <Form.Item
                  name="password"
                  label="账号密码"
                  rules={[{ required: true, message: "请输入密码" }]}
                >
                  <PasswordField />
                </Form.Item>
                <Form.Item name="permission" label="可访问主机">
                  <Input placeholder="% / localhost / IP" />
                </Form.Item>
              </Space>
            ) : null
          }
        </Form.Item>
        <Form.Item name="description" label="描述">
          <Input.TextArea rows={2} />
        </Form.Item>
      </Form>
    </Modal>
  );
}
