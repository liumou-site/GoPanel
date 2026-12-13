/** 上游新增/编辑表单 Modal（后端节点是全局基础资源，上游以绑定关系引用节点） */
import { useCallback, useEffect, useState } from "react";
import { Form, Input, InputNumber, Modal, Select, Switch, message } from "antd";
import { getUpstreamDetail, getUpstreamNodeList } from "@/api/upstream";
import type { UpstreamFormData } from "@/types/manager/network/request";
import type {
  UpstreamItem,
  UpstreamNodeBinding,
  UpstreamNodeItem,
} from "@/types/manager/network/response";
import { reportError } from "@/utils/error";
import UpstreamNodeBinder from "./UpstreamNodeBinder";

interface UpstreamFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record?: UpstreamItem | null; /** 编辑时的上游记录（可选，新增时为 null） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    /** 提交回调（必填） */
    data: UpstreamFormData & { bindings: UpstreamNodeBinding[] },
  ) => Promise<void>;
}

export default function UpstreamForm({
  open,
  record,
  onCancel,
  onSubmit,
}: UpstreamFormProps) {
  const [form] = Form.useForm<UpstreamFormData>();
  const [nodes, setNodes] = useState<UpstreamNodeItem[]>([]);
  const [bindings, setBindings] = useState<UpstreamNodeBinding[]>([]);
  const isEdit = !!record?.id;

  const fetchNodes = useCallback(
    () =>
      getUpstreamNodeList({ page: 1, size: 500 })
        .then((res) => setNodes(res.list || []))
        .catch((e) => {
          message.error(reportError(e, "加载后端节点失败"));
        }),
    [],
  );

  useEffect(() => {
    if (!open) return;
    form.setFieldsValue({
      name: record?.name || "",
      protocol: record?.protocol || "http",
      load_balance: record?.load_balance || "round_robin",
      weight: record?.weight || 1,
      max_fails: record?.max_fails || 3,
      fail_timeout: record?.fail_timeout || 10,
      health_check: record?.health_check || "off",
      health_path: record?.health_path || "/",
      status: record?.status || "enabled",
      remark: record?.remark || "",
    });
    // 节点资源下拉 + 已有绑定回填（编辑态从详情取绑定的权重/备用）
    fetchNodes();
    if (record?.uuid) {
      getUpstreamDetail(record.uuid)
        .then((detail) => {
          setBindings(
            (detail.nodes || []).map((n) => ({
              node_uuid: n.uuid,
              weight: n.weight || 1,
              backup: n.backup || "off",
            })),
          );
        })
        .catch((e) => message.error(reportError(e, "加载节点绑定失败")));
    } else {
      setBindings([]);
    }
  }, [open, record, form, fetchNodes]);

  const handleOk = async () => {
    const values = await form.validateFields();
    if (bindings.length === 0) {
      message.warning("请至少绑定一个后端节点");
      return;
    }
    await onSubmit({ ...values, bindings });
  };

  return (
    <Modal
      title={isEdit ? "编辑上游" : "新增上游"}
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      destroyOnHidden
      width={720}
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        <Form.Item
          label="上游名称"
          name="name"
          rules={[{ required: true, message: "请输入上游名称" }]}
        >
          <Input placeholder="如：web-server-01" />
        </Form.Item>
        <div style={{ display: "flex", gap: 16 }}>
          <Form.Item label="协议" name="protocol" style={{ flex: 1 }}>
            <Select
              options={[
                { value: "http", label: "HTTP" },
                { value: "https", label: "HTTPS" },
                { value: "tcp", label: "TCP" },
              ]}
            />
          </Form.Item>
          <Form.Item
            label="负载均衡"
            name="load_balance"
            tooltip="策略对整组生效：网站只引用上游组，不再单独配置"
            style={{ flex: 1.2 }}
          >
            <Select
              options={[
                { value: "round_robin", label: "轮询" },
                { value: "ip_hash", label: "IP 哈希（会话保持）" },
                { value: "least_conn", label: "最少连接" },
                { value: "random", label: "随机" },
              ]}
            />
          </Form.Item>
          <Form.Item label="状态" name="status" style={{ flex: 1 }}>
            <Select
              options={[
                { value: "enabled", label: "启用" },
                { value: "disabled", label: "禁用" },
              ]}
            />
          </Form.Item>
        </div>
        <div style={{ display: "flex", gap: 16 }}>
          <Form.Item
            label="默认权重"
            name="weight"
            tooltip="新建节点绑定时的初始权重；各绑定的权重在下方单独调整"
            style={{ flex: 1 }}
          >
            <InputNumber min={1} max={100} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item label="最大失败次数" name="max_fails" style={{ flex: 1 }}>
            <InputNumber min={1} max={100} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label="失败超时（秒）"
            name="fail_timeout"
            style={{ flex: 1 }}
          >
            <InputNumber min={1} max={3600} style={{ width: "100%" }} />
          </Form.Item>
        </div>
        <Form.Item
          label="健康检查路径"
          name="health_path"
          tooltip="健康检查总开关在下方设置，路径对所有节点生效"
        >
          <Input placeholder="如：/health" />
        </Form.Item>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>
      </Form>

      <UpstreamNodeBinder
        bindings={bindings}
        onChange={setBindings}
        nodes={nodes}
        defaultWeight={record?.weight || 1}
        onNodesRefreshed={fetchNodes}
      />

      <Form.Item
        label="健康检查（总开关）"
        name="health_check"
        valuePropName="checked"
        style={{ marginTop: 16 }}
      >
        <Switch
          checkedChildren="开启"
          unCheckedChildren="关闭"
          onChange={(checked) =>
            form.setFieldsValue({ health_check: checked ? "on" : "off" })
          }
        />
      </Form.Item>
    </Modal>
  );
}
