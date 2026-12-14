/** 上游表单内的后端节点绑定区：多选绑定 + 就地新增节点（建完即绑定） */
import { useState } from "react";
import { Button, Form, InputNumber, Select, Space, Tag, message } from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { addUpstreamNode } from "@/api/upstream";
import type {
  UpstreamNodeBinding,
  UpstreamNodeItem,
} from "@/types/manager/network/response";
import { reportError } from "@/utils/error";
import UpstreamNodeFormModal from "./UpstreamNodeFormModal";
import { emptyNodeForm } from "./upstreamNodeForm";
import type { NodeFormValue } from "./upstreamNodeForm";

interface UpstreamNodeBinderProps {
  bindings: UpstreamNodeBinding[];
  onChange: (next: UpstreamNodeBinding[]) => void;
  nodes: UpstreamNodeItem[];
  defaultWeight: number;
  onNodesRefreshed: () => Promise<void>;
}

export default function UpstreamNodeBinder({
  bindings,
  onChange,
  nodes,
  defaultWeight,
  onNodesRefreshed,
}: UpstreamNodeBinderProps) {
  const [nodeForm] = Form.useForm<NodeFormValue>();
  const [nodeFormOpen, setNodeFormOpen] = useState(false);
  const [addingNode, setAddingNode] = useState(false);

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
      .filter((b): b is UpstreamNodeBinding => !!b);
    onChange([...kept, ...added]);
  };

  const updateBinding = (idx: number, patch: Partial<UpstreamNodeBinding>) => {
    onChange(bindings.map((b, i) => (i === idx ? { ...b, ...patch } : b)));
  };

  /** 在上游表单内直接调起「新增后端节点」弹窗 */
  const openAddNode = () => {
    nodeForm.resetFields();
    nodeForm.setFieldsValue(emptyNodeForm);
    setNodeFormOpen(true);
  };

  /** 新建节点后刷新下拉并立即绑定（权重取默认，可在下方行内继续调整） */
  const handleAddNode = async () => {
    const values = await nodeForm.validateFields();
    try {
      setAddingNode(true);
      const res = await addUpstreamNode(values);
      message.success("后端节点创建成功，已加入绑定");
      await onNodesRefreshed();
      onChange([
        ...bindings,
        { node_uuid: res.uuid, weight: defaultWeight, backup: "off" },
      ]);
      setNodeFormOpen(false);
      nodeForm.resetFields();
    } catch (err) {
      message.error(reportError(err, "新增后端节点失败"));
    } finally {
      setAddingNode(false);
    }
  };

  return (
    <>
      <div
        style={{
          marginBottom: 8,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        <span style={{ fontWeight: 600 }}>绑定后端节点</span>
        <Button
          type="link"
          size="small"
          icon={<PlusOutlined />}
          onClick={openAddNode}
        >
          添加后端节点
        </Button>
      </div>
      <Select
        mode="multiple"
        style={{ width: "100%", marginBottom: 12 }}
        placeholder="选择要绑定的后端节点（节点是全局资源，可被多个上游复用）"
        value={bindings.map((b) => b.node_uuid)}
        onChange={changeBindings}
        options={nodes.map((n) => ({
          value: n.uuid,
          label: `${n.name}（${(n.protocol || "http").toUpperCase()} ${n.address}:${n.port}）`,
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
                  {(node.protocol || "http").toUpperCase()} {node.address}:
                  {node.port}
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
              onClick={() => onChange(bindings.filter((_, i) => i !== idx))}
            />
          </Space>
        );
      })}
      {nodes.length === 0 ? (
        <div style={{ color: "var(--text-3)", fontSize: 12 }}>
          暂无后端节点资源，可点击「添加后端节点」创建，或由应用商店安装时自动创建。
        </div>
      ) : null}
      <UpstreamNodeFormModal
        open={nodeFormOpen}
        editing={null}
        form={nodeForm}
        onSubmit={handleAddNode}
        onCancel={() => setNodeFormOpen(false)}
        confirmLoading={addingNode}
      />
    </>
  );
}
