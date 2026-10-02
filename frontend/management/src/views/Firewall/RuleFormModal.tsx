/** 防火墙规则新增表单弹窗 */
import { useEffect, useState } from "react";
import { Form, Input, Modal, Select, Switch, message } from "antd";
import { addFirewallRule } from "@/api/firewall";
import type { FirewallRuleForm } from "@/types/firewall/request";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  backend: string; /** 防火墙后端实现标识（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSuccess: () => void; /** 规则添加成功回调（必填） */
}

const actionOptions = [
  { value: "allow", label: "放行（allow）" },
  { value: "deny", label: "拒绝并丢弃（deny / drop）" },
  { value: "reject", label: "拒绝并返回不可达（reject）" },
];

const protocolOptions = [
  { value: "tcp", label: "TCP" },
  { value: "udp", label: "UDP" },
  { value: "", label: "全部协议" },
];

/** 规则新增弹窗：与后端 CreateRuleOption 字段一一对应 */
export default function RuleFormModal({
  open,
  backend,
  onCancel,
  onSuccess,
}: Props) {
  const [form] = Form.useForm<FirewallRuleForm>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (open) {
      form.setFieldsValue({
        action: "allow",
        direction: "in",
        protocol: "tcp",
      });
    }
  }, [open, form]);

  const handleOk = async () => {
    let values: FirewallRuleForm;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    if (!values.port && !values.source && !values.dest) {
      message.warning("端口、来源地址与目标地址至少填写一项");
      return;
    }
    setSubmitting(true);
    try {
      await addFirewallRule({ ...values, backend });
      message.success("规则已添加");
      form.resetFields();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "添加规则失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="新增防火墙规则"
      open={open}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={submitting}
      destroyOnHidden
      width={560}
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="action"
          label="动作"
          rules={[{ required: true, message: "请选择动作" }]}
        >
          <Select options={actionOptions} />
        </Form.Item>
        <Form.Item name="direction" label="方向">
          <Select
            options={[
              { value: "in", label: "入站（in）" },
              { value: "out", label: "出站（out）" },
            ]}
          />
        </Form.Item>
        <Form.Item name="protocol" label="协议">
          <Select options={protocolOptions} />
        </Form.Item>
        <Form.Item
          name="port"
          label="端口"
          tooltip="单个端口（80）或端口范围（8000-8100）"
        >
          <Input placeholder="如 80 或 8000-8100" allowClear />
        </Form.Item>
        <Form.Item
          name="source"
          label="来源地址"
          tooltip="留空表示任意来源，支持 CIDR（如 10.0.0.0/8）"
        >
          <Input placeholder="如 10.0.0.0/8，留空表示任意" allowClear />
        </Form.Item>
        <Form.Item name="dest" label="目标地址" tooltip="出站规则常用">
          <Input placeholder="如 8.8.8.8，留空表示任意" allowClear />
        </Form.Item>
        <Form.Item
          name="zone"
          label="区域 / 表链"
          tooltip="firewalld 区域，如 public"
        >
          <Input placeholder="留空使用默认区域或 filter/input" allowClear />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input placeholder="可选，便于日后识别" allowClear />
        </Form.Item>
        <Form.Item
          name="permanent"
          label="持久化规则"
          valuePropName="checked"
          initialValue
          tooltip="默认持久化：下发规则后同步写入持久化配置，重启后依然生效。关闭则规则只在当前运行期有效（重启后失效）；firewalld / ufw 的规则写入即持久，关闭此项对其无效"
        >
          <Switch
            checkedChildren="重启后仍生效"
            unCheckedChildren="仅本次运行"
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
