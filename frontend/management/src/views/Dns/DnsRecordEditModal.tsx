/** DNS 解析记录编辑弹窗：修改记录值与 TTL */

import { Input, Modal, Space } from "antd";
import type { DNSRecord } from "@/types/dns/response";

interface DnsRecordEditModalProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record: DNSRecord | null; /** 正在编辑的 DNS 记录（必填） */
  value: string; /** 当前记录值（必填） */
  ttl: number; /** 当前 TTL 值（必填） */
  onValueChange: (value: string) => void; /** 记录值变更回调（必填） */
  onTtlChange: (ttl: number) => void; /** TTL 变更回调（必填） */
  onOk: () => void; /** 确认保存回调（必填） */
  onCancel: () => void; /** 取消回调（必填） */
}

export default function DnsRecordEditModal({
  open,
  record,
  value,
  ttl,
  onValueChange,
  onTtlChange,
  onOk,
  onCancel,
}: DnsRecordEditModalProps) {
  return (
    <Modal
      title={`编辑解析记录 - ${record?.full_domain || ""}`}
      open={open}
      onOk={onOk}
      onCancel={onCancel}
    >
      <Space direction="vertical" style={{ width: "100%" }} size="middle">
        <Input
          addonBefore="记录值"
          value={value}
          onChange={(e) => onValueChange(e.target.value)}
        />
        <Input
          addonBefore="TTL"
          type="number"
          value={ttl}
          onChange={(e) => onTtlChange(Number(e.target.value) || 600)}
        />
      </Space>
    </Modal>
  );
}
