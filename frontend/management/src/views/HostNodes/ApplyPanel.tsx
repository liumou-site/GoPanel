/**
 * 待审批接入申请（主节点侧）
 *
 * 子节点只填主节点地址即可发起申请；管理员在这里同意或拒绝。
 * 同意后主节点创建节点并生成与该节点 UUID 绑定的专属 API Key，
 * 明文只回传给发起申请的节点（本页面不显示、也无法再次查看）。
 */
import { useState } from "react";
import { Button, Input, Modal, Popconfirm, Space, Table, Tag } from "antd";
import type { HostNodeApplyItem } from "@/types/host/response";

interface ApplyPanelProps {
  /** 待审批申请 */
  applies: HostNodeApplyItem[];
  /** 是否加载中 */
  loading: boolean;
  /** 同意接入 */
  onApprove: (record: HostNodeApplyItem) => void;
  /** 拒绝接入（remark 回传给申请方） */
  onReject: (record: HostNodeApplyItem, remark: string) => void;
  /** 刷新列表 */
  onRefresh: () => void;
}

export default function ApplyPanel({
  applies,
  loading,
  onApprove,
  onReject,
  onRefresh,
}: ApplyPanelProps) {
  const [rejecting, setRejecting] = useState<HostNodeApplyItem | null>(null);
  const [remark, setRemark] = useState("");

  const handleReject = () => {
    if (rejecting) {
      onReject(rejecting, remark.trim());
    }
    setRejecting(null);
    setRemark("");
  };

  return (
    <div className="hostnode-apply-panel">
      <div className="hostnode-agent-head">
        <span className="hostnode-agent-title">待审批接入申请</span>
        <Tag color={applies.length > 0 ? "gold" : "default"}>
          {applies.length} 条
        </Tag>
        <Button size="small" onClick={onRefresh} loading={loading}>
          刷新
        </Button>
      </div>
      <Table<HostNodeApplyItem>
        rowKey="uuid"
        size="small"
        loading={loading}
        dataSource={applies}
        pagination={false}
        locale={{
          emptyText:
            "暂无待审批申请：子节点在「本机接入」里填写主节点地址即可发起",
        }}
        columns={[
          { title: "主机名", dataIndex: "hostname", width: 160 },
          {
            title: "地址",
            dataIndex: "address",
            width: 220,
            render: (value: string) => value || "-",
          },
          {
            title: "平台",
            width: 160,
            render: (_, record) =>
              [record.os, record.arch, record.version]
                .filter(Boolean)
                .join(" / ") || "-",
          },
          {
            title: "申请时间",
            dataIndex: "created",
            width: 170,
            render: (value: number) =>
              value ? new Date(value * 1000).toLocaleString() : "-",
          },
          {
            title: "操作",
            width: 180,
            render: (_, record) => (
              <Space size="small">
                <Popconfirm
                  title={`同意 ${record.hostname} 接入？`}
                  description="同意后立即创建节点并下发专属 API Key，凭据只回传给发起申请的节点。"
                  onConfirm={() => onApprove(record)}
                >
                  <Button type="link" size="small">
                    同意
                  </Button>
                </Popconfirm>
                <Button
                  type="link"
                  size="small"
                  danger
                  onClick={() => setRejecting(record)}
                >
                  拒绝
                </Button>
              </Space>
            ),
          },
        ]}
      />
      <Modal
        title={`拒绝 ${rejecting?.hostname || ""} 的接入申请`}
        open={!!rejecting}
        onCancel={() => setRejecting(null)}
        onOk={handleReject}
        okText="拒绝"
        okButtonProps={{ danger: true }}
      >
        <Input.TextArea
          value={remark}
          onChange={(e) => setRemark(e.target.value)}
          rows={3}
          maxLength={255}
          placeholder="拒绝原因（会展示给申请方，可留空）"
        />
      </Modal>
    </div>
  );
}
