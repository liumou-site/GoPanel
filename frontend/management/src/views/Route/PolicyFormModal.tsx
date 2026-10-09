/** 新增策略路由表单弹窗（对应后端 PolicyCreateRequest） */
import { useEffect, useState } from "react";
import { Form, Input, InputNumber, Modal, Select, Switch, message } from "antd";
import { addRoutePolicy } from "@/api/route";
import type { RoutePolicyCreateParams } from "@/types/route/request";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开 */
  onCancel: () => void; /** 取消回调 */
  onSuccess: () => void; /** 成功回调 */
}

export default function PolicyFormModal({ open, onCancel, onSuccess }: Props) {
  const [form] = Form.useForm<RoutePolicyCreateParams>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (open) {
      form.setFieldsValue({
        family: "ipv4",
        priority: 0,
        table: "main",
        persist: true,
      });
    }
  }, [open, form]);

  const handleOk = async () => {
    let values: RoutePolicyCreateParams;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSubmitting(true);
    try {
      await addRoutePolicy(values);
      message.success("策略路由已添加");
      form.resetFields();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "添加策略路由失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="新增策略路由"
      open={open}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={submitting}
      destroyOnHidden
      width={600}
    >
      <Form form={form} layout="vertical">
        <Form.Item name="family" label="地址族" rules={[{ required: true }]}>
          <Select
            options={[
              { value: "ipv4", label: "IPv4" },
              { value: "ipv6", label: "IPv6" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="priority"
          label="优先级"
          tooltip="值越小越先生效；填 0 由面板自动取一个空档（从 1000 起）"
        >
          <InputNumber min={0} max={32765} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item
          name="from"
          label="源地址条件"
          tooltip="留空表示不限；与目标地址、标记至少填一项"
        >
          <Input placeholder="如 192.168.2.0/24" allowClear />
        </Form.Item>
        <Form.Item name="to" label="目标地址条件" tooltip="留空表示不限">
          <Input placeholder="如 10.0.0.0/8" allowClear />
        </Form.Item>
        <Form.Item
          name="fwmark"
          label="防火墙标记"
          tooltip="配合 iptables/nftables 的 mark 使用，如 0x1"
        >
          <Input placeholder="如 0x1" allowClear />
        </Form.Item>
        <Form.Item name="table" label="查表" tooltip="命中条件后查询的路由表">
          <Select
            options={[
              { value: "main", label: "main（主表）" },
              { value: "100", label: "100（自定义表）" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="persist"
          label="持久化"
          tooltip="写入系统网络配置，重启后仍保留"
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
      </Form>
    </Modal>
  );
}
