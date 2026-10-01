/** 上游新增/编辑表单 Modal（后端节点是唯一事实来源，支持多节点负载均衡） */
import { useEffect, useState } from "react";
import {
  Button,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Switch,
  message,
} from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { getUpstreamNodeList } from "@/api/upstream";
import type { UpstreamFormData } from "@/types/manager/network/request";
import type {
  UpstreamItem,
  UpstreamNodeItem,
} from "@/types/manager/network/response";
import { reportError } from "@/utils/error";

interface UpstreamFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record?: UpstreamItem | null; /** 编辑时的上游记录（可选，新增时为 null） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    /** 提交回调（必填） */
    data: UpstreamFormData & { nodes: UpstreamNodeItem[] },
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
  const isEdit = !!record?.id;

  useEffect(() => {
    if (open) {
      form.setFieldsValue({
        name: record?.name || "",
        protocol: record?.protocol || "http",
        weight: record?.weight || 1,
        max_fails: record?.max_fails || 3,
        fail_timeout: record?.fail_timeout || 10,
        health_check: record?.health_check || "off",
        health_path: record?.health_path || "/",
        status: record?.status || "enabled",
        remark: record?.remark || "",
      });
      // 编辑态：加载该上游已配置的后端节点
      if (record?.id) {
        getUpstreamNodeList(record.id)
          .then((res) => setNodes(res.list || []))
          .catch((e) => message.error(reportError(e, "加载节点失败")));
      } else {
        setNodes([{ name: "", address: "", port: 80 }]);
      }
    }
  }, [open, record, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    const valid = nodes.filter((n) => (n.address || "").trim() !== "");
    if (valid.length === 0) {
      message.warning("请至少配置一个后端节点");
      return;
    }
    await onSubmit({ ...values, nodes: valid });
  };

  const updateNode = (idx: number, patch: Partial<UpstreamNodeItem>) => {
    setNodes(nodes.map((n, i) => (i === idx ? { ...n, ...patch } : n)));
  };

  return (
    <Modal
      title={isEdit ? "编辑上游" : "新增上游"}
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      destroyOnClose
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
          <Form.Item label="状态" name="status" style={{ flex: 1 }}>
            <Select
              options={[
                { value: "enabled", label: "启用" },
                { value: "disabled", label: "禁用" },
              ]}
            />
          </Form.Item>
          <Form.Item label="组权重" name="weight" style={{ width: 120 }}>
            <InputNumber min={1} max={100} style={{ width: "100%" }} />
          </Form.Item>
        </div>
        <div style={{ display: "flex", gap: 16 }}>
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

      <div style={{ marginBottom: 8, fontWeight: 600 }}>
        后端节点（唯一事实来源，代理渲染与探活均以此为准）
      </div>
      {nodes.map((node, idx) => (
        <Space
          key={node.id ?? `new-${idx}`}
          style={{ display: "flex", marginBottom: 8 }}
          wrap
        >
          <Input
            addonBefore="名称"
            style={{ width: 130 }}
            value={node.name || ""}
            onChange={(e) => updateNode(idx, { name: e.target.value })}
          />
          <Input
            addonBefore="地址"
            style={{ width: 200 }}
            value={node.address || ""}
            onChange={(e) => updateNode(idx, { address: e.target.value })}
          />
          <InputNumber
            addonBefore="端口"
            min={1}
            max={65535}
            style={{ width: 150 }}
            value={node.port}
            onChange={(v) => updateNode(idx, { port: Number(v) || 80 })}
          />
          <InputNumber
            addonBefore="权重"
            min={1}
            max={100}
            style={{ width: 130 }}
            value={node.weight || 1}
            onChange={(v) => updateNode(idx, { weight: Number(v) || 1 })}
          />
          <Select
            style={{ width: 100 }}
            value={node.backup || "off"}
            options={[
              { value: "off", label: "常规" },
              { value: "on", label: "备份" },
            ]}
            onChange={(v) => updateNode(idx, { backup: v })}
          />
          <Button
            size="small"
            danger
            icon={<DeleteOutlined />}
            onClick={() => setNodes(nodes.filter((_, i) => i !== idx))}
          />
        </Space>
      ))}
      <Button
        type="dashed"
        block
        icon={<PlusOutlined />}
        onClick={() =>
          setNodes([...nodes, { name: "", address: "", port: 80 }])
        }
      >
        添加节点
      </Button>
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
