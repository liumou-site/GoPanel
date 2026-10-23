/** 端口转发新增表单弹窗（与后端 PortForwardOption 对应；socat 引擎） */
import { useEffect, useState } from "react";
import { Alert, Form, Input, Modal, Select, message } from "antd";
import {
  addPortForward,
  addPortForwardAt,
  getForwardStatusAt,
} from "@/api/firewall";
import type { PortForwardForm } from "@/types/firewall/request";
import type { ForwardStatus } from "@/types/firewall/response";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开 */
  onCancel: () => void; /** 取消回调 */
  onSuccess: () => void; /** 成功回调 */
  /** 是否综合视图（显示目标节点选择） */
  isAll?: boolean;
  /** 可选受管节点（综合视图目标节点数据源） */
  nodes?: { uuid: string; name: string }[];
  /** 综合视图默认目标节点（当前节点筛选值；undefined → 本机） */
  defaultNode?: string;
}

const portRule = [
  { required: true, message: "请输入端口" },
  { pattern: /^\d+$/, message: "请输入 1~65535 的端口号" },
];

export default function ForwardFormModal({
  open,
  onCancel,
  onSuccess,
  isAll,
  nodes,
  defaultNode,
}: Props) {
  const [form] = Form.useForm<PortForwardForm>();
  const [submitting, setSubmitting] = useState(false);
  /** 综合视图的目标节点（'' = 本机） */
  const [target, setTarget] = useState("");
  /** 目标节点的转发引擎状态（socat 不可用则不能新增） */
  const [engine, setEngine] = useState<ForwardStatus | null>(null);
  const [checking, setChecking] = useState(false);

  useEffect(() => {
    if (open) {
      form.setFieldsValue({ protocol: "tcp", dst_ip: "127.0.0.1" });
      setTarget(defaultNode ?? "");
      setEngine(null);
    }
  }, [open, form, defaultNode]);

  // 综合视图：按所选节点探测 socat（各节点安装情况可能不同）
  useEffect(() => {
    if (!open || !isAll) return;
    let alive = true;
    setChecking(true);
    getForwardStatusAt(target)
      .then((res) => alive && setEngine(res.status))
      .catch(() => alive && setEngine(null))
      .finally(() => alive && setChecking(false));
    return () => {
      alive = false;
    };
  }, [open, isAll, target]);

  const handleOk = async () => {
    let values: PortForwardForm;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    if (isAll && engine && !engine.available) {
      message.error("目标节点未安装 socat，无法新增端口转发");
      return;
    }
    setSubmitting(true);
    try {
      if (isAll) {
        await addPortForwardAt(target, values);
      } else {
        await addPortForward(values);
      }
      message.success("转发规则已添加");
      form.resetFields();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "添加转发规则失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const blocked = Boolean(isAll && engine && !engine.available);

  return (
    <Modal
      title="新增端口转发"
      open={open}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={submitting}
      okButtonProps={{ disabled: blocked || (isAll && checking) }}
      destroyOnHidden
      width={560}
    >
      {isAll && (
        <>
          <Alert
            type="info"
            showIcon
            className="fw-check-alert"
            message="综合视图：转发规则将下发到下面选中的节点"
          />
          <div style={{ marginBottom: 16 }}>
            <Select
              value={target}
              onChange={setTarget}
              style={{ width: "100%" }}
              options={[
                { value: "", label: "主节点" },
                ...(nodes || []).map((node) => ({
                  value: node.uuid,
                  label: node.name,
                })),
              ]}
            />
          </div>
          {engine && !engine.available && (
            <Alert
              type="warning"
              showIcon
              className="fw-check-alert"
              message="目标节点未安装 socat，无法新增端口转发"
              description={engine.message}
            />
          )}
        </>
      )}
      <Form form={form} layout="vertical">
        <Form.Item name="protocol" label="协议" rules={[{ required: true }]}>
          <Select
            options={[
              { value: "tcp", label: "TCP" },
              { value: "udp", label: "UDP" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="src_port"
          label="源端口（本机入口端口）"
          rules={portRule}
          tooltip="外部访问本机的该端口时由 socat 转发到目标；该端口已被占用（含其他转发规则）时将拒绝添加"
        >
          <Input placeholder="如 8080" />
        </Form.Item>
        <Form.Item
          name="dst_ip"
          label="目标 IP"
          tooltip="127.0.0.1 表示转发到本机；其他 IP 表示转发到其他服务器"
        >
          <Input placeholder="127.0.0.1" allowClear />
        </Form.Item>
        <Form.Item name="dst_port" label="目标端口" rules={portRule}>
          <Input placeholder="如 80" />
        </Form.Item>
        <Form.Item
          name="in_iface"
          label="入口网卡"
          tooltip="留空表示所有网卡，如 eth0"
        >
          <Input placeholder="留空表示所有网卡" allowClear />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input placeholder="可选，便于日后识别" allowClear />
        </Form.Item>
      </Form>
    </Modal>
  );
}
