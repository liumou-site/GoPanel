/**
 * 本机接入面板（子节点侧）
 *
 * 每台 GoPanel 既是主节点也是潜在的子节点：把主节点的访问地址与令牌填进来，
 * 本机才开始接受该主节点管理（/api/agent/* 放行）。
 * 与主节点「注册命令」做的是同一件事，区别只是这里用表单、那里用命令。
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
import { useNodeAgent } from "@/hooks/useNodeAgent";
import "./hostnodes.css";

export default function AgentPanel() {
  const { self, loading, saving, save, clear } = useNodeAgent();
  const [master, setMaster] = useState("");
  const [token, setToken] = useState("");

  const configured = !!self?.configured;

  const handleSave = async () => {
    if (await save(master, token)) {
      setMaster("");
      setToken("");
    }
  };

  return (
    <div className="hostnode-agent-panel">
      <div className="hostnode-agent-head">
        <span className="hostnode-agent-title">本机接入</span>
        {configured ? <Tag color="green">已接入主节点</Tag> : <Tag>未接入</Tag>}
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
              key: "hostname",
              label: "主机名",
              children: self?.hostname || "-",
            },
            { key: "version", label: "版本", children: self?.version || "-" },
            {
              key: "platform",
              label: "平台",
              children:
                self?.os && self?.arch ? `${self.os}/${self.arch}` : "-",
            },
          ]}
        />
      </Spin>
      <Alert
        type={configured ? "success" : "info"}
        showIcon
        message={
          configured
            ? self?.master
              ? `本机已接入主节点 ${self.master}：可被在线探测，并在其资源页切换管理本机资源。`
              : "本机已保存接入令牌，但未记录主节点地址，建议用最新令牌重新接入一次。"
            : "填写主节点的访问地址与接入令牌，本机才会响应主节点的探测与资源请求。"
        }
        description={`agent 协议版本 ${self?.protocol || "-"}；未接入时 /api/agent/* 一律返回 401。主节点「主机节点」页可复制整条注册命令，效果与此表单一致。`}
        style={{ marginBottom: 12 }}
      />
      <Space.Compact style={{ width: "100%" }}>
        <Input
          value={master}
          onChange={(e) => setMaster(e.target.value)}
          placeholder="主节点地址，如 http://10.0.0.1:12395"
          style={{ width: "34%" }}
          allowClear
        />
        <Input.Password
          value={token}
          onChange={(e) => setToken(e.target.value)}
          placeholder="粘贴主节点签发的接入令牌"
          autoComplete="off"
        />
        <Button type="primary" loading={saving} onClick={handleSave}>
          {configured ? "更新接入" : "保存接入"}
        </Button>
        {configured && (
          <Popconfirm
            title="解除本机接入？"
            description="解除后本机立即停止响应任何主节点的请求。"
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
