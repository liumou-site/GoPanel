/** 上游新增/编辑表单 Modal（后端节点是全局基础资源，上游以绑定关系引用节点） */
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
  Tag,
  message,
} from "antd";
import { DeleteOutlined } from "@ant-design/icons";
import { getUpstreamDetail, getUpstreamNodeList } from "@/api/upstream";
import type { UpstreamFormData } from "@/types/manager/network/request";
import type {
  UpstreamItem,
  UpstreamNodeBinding,
  UpstreamNodeItem,
} from "@/types/manager/network/response";
import { reportError } from "@/utils/error";

interface UpstreamFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record?: UpstreamItem | null; /** 编辑时的上游记录（可选，新增时为 null） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    /** 提交回调（必填） */
    data: UpstreamFormData & { bindings: UpstreamNodeBinding[] },
  ) => Promise<void>;
}

/** 绑定编辑行（节点 UUID + 该绑定的权重/备用） */
interface BindingRow extends UpstreamNodeBinding {}

export default function UpstreamForm({
  open,
  record,
  onCancel,
  onSubmit,
}: UpstreamFormProps) {
  const [form] = Form.useForm<UpstreamFormData>();
  const [nodes, setNodes] = useState<UpstreamNodeItem[]>([]);
  const [bindings, setBindings] = useState<BindingRow[]>([]);
  const isEdit = !!record?.id;

  useEffect(() => {
    if (!open) return;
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
    // 节点资源下拉 + 已有绑定回填（编辑态从详情取绑定的权重/备用）
    getUpstreamNodeList({ page: 1, size: 500 })
      .then((res) => setNodes(res.list || []))
      .catch((e) => message.error(reportError(e, "加载后端节点失败")));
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
  }, [open, record, form]);

  const defaultWeight = record?.weight || 1;

  const handleOk = async () => {
    const values = await form.validateFields();
    if (bindings.length === 0) {
      message.warning("请至少绑定一个后端节点");
      return;
    }
    await onSubmit({ ...values, bindings });
  };

  /** 已绑定的节点 UUID 集合（下拉去重） */
  const boundIds = new Set(bindings.map((b) => b.node_uuid));
  const nodeMap = new Map(nodes.map((n) => [n.uuid, n]));

  const changeBindings = (uuids: string[]) => {
    // Select 变更：保留已选绑定（编辑权重），新选的以默认权重追加
    const existing = bindings.filter((b) => uuids.includes(b.node_uuid));
    const added = uuids
      .filter((uuid) => !boundIds.has(uuid))
      .map((uuid) => ({
        node_uuid: uuid,
        weight: defaultWeight,
        backup: "off",
      }));
    const kept = uuids
      .map((uuid) => existing.find((b) => b.node_uuid === uuid))
      .filter((b): b is BindingRow => !!b);
    setBindings([...kept, ...added]);
  };

  const updateBinding = (idx: number, patch: Partial<BindingRow>) => {
    setBindings(bindings.map((b, i) => (i === idx ? { ...b, ...patch } : b)));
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
          <Form.Item
            label="默认权重"
            name="weight"
            tooltip="新建节点绑定时的初始权重；各绑定的权重在下方单独调整"
            style={{ width: 120 }}
          >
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

      <div style={{ marginBottom: 8, fontWeight: 600 }}>绑定后端节点</div>
      <Select
        mode="multiple"
        style={{ width: "100%", marginBottom: 12 }}
        placeholder="选择要绑定的后端节点（节点是全局资源，可被多个上游复用）"
        value={bindings.map((b) => b.node_uuid)}
        onChange={changeBindings}
        optionFilterProp="label"
        options={nodes.map((n) => ({
          value: n.uuid,
          label: `${n.name}（${n.address}:${n.port}）`,
          disabled: false,
        }))}
      />
      {bindings.map((b, idx) => {
        const node = nodeMap.get(b.node_uuid);
        return (
          <Space
            key={b.node_uuid}
            style={{ display: "flex", marginBottom: 8 }}
            wrap
          >
            <span style={{ minWidth: 220, display: "inline-block" }}>
              {node ? node.name : `节点 ${b.node_uuid}`}
              {node ? (
                <Tag
                  style={{ marginLeft: 6 }}
                  color={node.online === "on" ? "green" : "default"}
                >
                  {node.address}:{node.port}
                </Tag>
              ) : null}
            </span>
            <InputNumber
              addonBefore="权重"
              min={1}
              max={100}
              style={{ width: 140 }}
              value={b.weight || 1}
              onChange={(v) => updateBinding(idx, { weight: Number(v) || 1 })}
            />
            <Select
              style={{ width: 100 }}
              value={b.backup || "off"}
              options={[
                { value: "off", label: "常规" },
                { value: "on", label: "备份" },
              ]}
              onChange={(v) => updateBinding(idx, { backup: v })}
            />
            <Button
              size="small"
              danger
              icon={<DeleteOutlined />}
              onClick={() => setBindings(bindings.filter((_, i) => i !== idx))}
            />
          </Space>
        );
      })}
      {nodes.length === 0 ? (
        <div style={{ color: "var(--text-3)", fontSize: 12 }}>
          暂无后端节点资源，请先在「后端节点」页签创建，或由应用商店安装时自动创建。
        </div>
      ) : null}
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
