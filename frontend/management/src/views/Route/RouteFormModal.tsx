/** 新增静态路由表单弹窗（对应后端 CreateRequest） */
import { useEffect, useState } from "react";
import {
  Checkbox,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Switch,
  message,
} from "antd";
import { addRouteRule } from "@/api/route";
import type { RouteCreateParams } from "@/types/route/request";
import type { RouteDevice } from "@/types/route/response";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开 */
  devices: RouteDevice[]; /** 网卡清单（出口选择） */
  onCancel: () => void; /** 取消回调 */
  onSuccess: () => void; /** 成功回调 */
}

/** 表单值：与请求体一致，仅 metric 允许为空 */
type FormValues = Omit<RouteCreateParams, "metric"> & { metric?: number };

export default function RouteFormModal({
  open,
  devices,
  onCancel,
  onSuccess,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (open) {
      form.setFieldsValue({
        family: "ipv4",
        table: "main",
        metric: 0,
        persist: true,
        on_link: false,
      });
    }
  }, [open, form]);

  const handleOk = async () => {
    let values: FormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSubmitting(true);
    try {
      await addRouteRule({ ...values, metric: values.metric || 0 });
      message.success("路由已添加");
      form.resetFields();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "添加路由失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="新增静态路由"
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
          name="destination"
          label="目标网段"
          rules={[{ required: true, message: "请输入目标网段" }]}
          tooltip="CIDR（如 10.0.0.0/8）或单个 IP；填 default 表示默认路由"
        >
          <Input placeholder="如 10.0.0.0/8" allowClear />
        </Form.Item>
        <Form.Item
          name="gateway"
          label="下一跳网关"
          tooltip="与出口网卡至少填一项；默认路由必须填网关"
        >
          <Input placeholder="如 192.168.1.1" allowClear />
        </Form.Item>
        <Form.Item
          name="device"
          label="出口网卡"
          tooltip="不填由内核按网关推算"
        >
          <Select
            allowClear
            placeholder="留空由内核推算"
            options={devices.map((d) => ({
              value: d.name,
              label: d.default ? `${d.name}（默认出口）` : d.name,
            }))}
          />
        </Form.Item>
        <Form.Item name="table" label="路由表" tooltip="默认写入 main 表">
          <Select
            options={[
              { value: "main", label: "main（主表）" },
              { value: "100", label: "100（自定义表）" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="metric"
          label="度量值"
          tooltip="同目标多条路由时，值小的优先；0 表示不设置"
        >
          <InputNumber min={0} max={2147483647} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item
          name="on_link"
          label="网关必须直连"
          tooltip="目标网段与网关不同网段时勾选（对应 ip route 的 onlink）"
          valuePropName="checked"
        >
          <Checkbox />
        </Form.Item>
        <Form.Item
          name="persist"
          label="持久化"
          tooltip="写入系统网络配置，重启后仍保留"
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          name="remark"
          label="备注"
          tooltip="仅用于日志，不影响路由行为"
        >
          <Input placeholder="可选" allowClear />
        </Form.Item>
      </Form>
    </Modal>
  );
}
