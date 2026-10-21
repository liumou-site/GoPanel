/**
 * 本机接入面板（子节点侧）
 *
 * 只填主节点的访问地址：本机主动提交接入申请，主节点管理员在
 * 「主机节点 - 待审批」里同意后，本机刷新即可领取与该节点 UUID 绑定的
 * 专属 API Key（不可复制到其它节点使用，也不会明文回显）。
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Descriptions,
  Input,
  Popconfirm,
  Space,
  Spin,
  Tag,
} from "antd";
import type { useNodeAgent } from "@/hooks/useNodeAgent";
import "./hostnodes.css";

/** 申请状态 → 展示文案与颜色 */
const APPLY_STATUS: Record<string, { text: string; color: string }> = {
  pending: { text: "待主节点审批", color: "gold" },
  approved: { text: "已通过", color: "green" },
  rejected: { text: "已拒绝", color: "red" },
};

interface AgentPanelProps {
  /** 本机接入状态（由页面持有并下传，与「接入申请」面板共用同一份数据） */
  agent: ReturnType<typeof useNodeAgent>;
}

export default function AgentPanel({ agent }: AgentPanelProps) {
  const { self, loading, saving, save, refresh, clear } = agent;
  const [master, setMaster] = useState("");

  const configured = !!self?.configured;
  const status = APPLY_STATUS[self?.apply_status || ""];

  const handleSave = async () => {
    if (await save(master)) {
      setMaster("");
    }
  };

  return (
    <div className="hostnode-agent-panel">
      <div className="hostnode-agent-head">
        <span className="hostnode-agent-title">本机接入</span>
        {configured ? <Tag color="green">已接入主节点</Tag> : <Tag>未接入</Tag>}
        {status && <Tag color={status.color}>{status.text}</Tag>}
      </div>
      <Spin spinning={loading}>
        <Descriptions
          size="small"
          column={4}
          className="hostnode-agent-desc"
          items={[
            {
              key: "master",
              label: "主节点",
              children: self?.master || "-",
            },
            {
              key: "node",
              label: "节点 ID",
              children: self?.node_uuid || "-",
            },
            {
              key: "hostname",
              label: "主机名",
              children: self?.hostname || "-",
            },
            {
              key: "platform",
              label: "平台",
              children:
                self?.os && self?.arch
                  ? `${self.os}/${self.arch} ${self.version || ""}`
                  : "-",
            },
          ]}
        />
      </Spin>
      <Alert
        type={configured ? "success" : "info"}
        showIcon
        message={
          configured
            ? `本机已被主节点 ${self?.master || ""} 纳管：可被在线探测，并在其资源页切换管理本机资源。`
            : "填写主节点访问地址并提交申请，主节点管理员同意后本机才会领取专属 API Key。"
        }
        description={
          configured
            ? "API Key 与本机节点 ID 绑定、不能拿到其它节点使用；主节点侧没有手动重置入口，只能删除节点使其失效。本机作为子节点期间不再接收其他节点的接入申请（最多两级）。"
            : "API Key 由主节点在同意时下发，与本机节点 ID 绑定、不能拿到其它节点使用；主节点侧没有手动重置入口，只能删除节点使其失效。"
        }
        style={{ marginBottom: 12 }}
      />
      <Space.Compact style={{ width: "100%" }}>
        <Input
          value={master}
          onChange={(e) => setMaster(e.target.value)}
          placeholder="主节点地址，如 http://10.0.0.1:12395"
          allowClear
        />
        <Button type="primary" loading={saving} onClick={handleSave}>
          {self?.apply_uuid ? "重新提交申请" : "提交接入申请"}
        </Button>
        {self?.apply_uuid && (
          <Button loading={saving} onClick={refresh}>
            刷新审批结果
          </Button>
        )}
        {configured && (
          <Popconfirm
            title="解除本机接入？"
            description="解除后本机立即停止响应任何主节点的请求；主节点侧节点记录与 API Key 需由管理员删除。"
            onConfirm={clear}
          >
            <Button danger loading={saving}>
              解除
            </Button>
          </Popconfirm>
        )}
      </Space.Compact>
    </div>
  );
}
