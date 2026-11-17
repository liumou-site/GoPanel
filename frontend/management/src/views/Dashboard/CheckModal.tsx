/**
 * 首页体检卡片弹窗：卡面只留分值 / 等级 / 待处理条数，完整数据在这里展开。
 *
 * 分两段取数，各有理由：
 *   - 概览（平均分、参与节点、必须/建议处理合计）来自父组件已取的 /dashboard/check，
 *     与卡面同源，弹窗里不该出现与卡面不一致的数字；
 *   - 逐节点明细（每台的分值、等级、问题分布、采集失败原因）在打开时按需拉
 *     /system/check/nodes —— 几十条体检项没必要跟着首页首屏一起下发。
 *
 * 弹窗不负责逐条处理建议：那是体检页（/manager/system-check）的职责，
 * 这里给一个「查看逐条明细」的出口即可。
 */

import { useEffect, useState } from "react";
import { Button, Modal, Progress, Space, Table, Tag, Typography } from "antd";
import { getSystemCheckNodes } from "@/api/system";
import type { DashboardCheckSummary } from "@/types/dashboard/response";
import type { SystemCheckNodeSummary } from "@/types/system/response";
import { reportError } from "@/utils/error";
import { formatDateTime } from "@/utils/format";
import { gradeOf } from "@/views/SystemCheck/grade";
import { nodeColumns } from "@/views/SystemCheck/nodes";

interface CheckModalProps {
  open: boolean; /** 是否打开（必填） */
  data: DashboardCheckSummary | null; /** 卡片已取的体检概览（必填，可能尚未加载完成） */
  onClose: () => void; /** 关闭回调（必填） */
  onOpenDetail: () => void; /** 跳转逐条明细页（必填） */
}

export default function CheckModal({
  open,
  data,
  onClose,
  onOpenDetail,
}: CheckModalProps) {
  const [nodes, setNodes] = useState<SystemCheckNodeSummary | null>(null);
  const [loading, setLoading] = useState(false);
  const meta = gradeOf(data?.grade);
  const available = Boolean(data?.available);

  // 打开时才拉逐节点明细：拿到一次后本会话不再重复请求（体检有 30 秒服务端缓存）
  useEffect(() => {
    if (!open || nodes) return;
    setLoading(true);
    getSystemCheckNodes()
      .then(setNodes)
      .catch((e) => reportError(e, "加载节点体检明细"))
      .finally(() => setLoading(false));
  }, [open, nodes]);

  return (
    <Modal
      open={open}
      onCancel={onClose}
      title="系统体检"
      width={780}
      className="check-modal"
      footer={[
        <Button key="detail" type="primary" onClick={onOpenDetail}>
          查看逐条明细
        </Button>,
        <Button key="close" onClick={onClose}>
          关闭
        </Button>,
      ]}
    >
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        <Space size="large" align="center" wrap>
          <Progress
            type="circle"
            size={92}
            percent={available ? (data?.score ?? 0) : 0}
            strokeColor={meta.color}
            format={() => (
              <span style={{ fontSize: 22, fontWeight: 600 }}>
                {available ? data?.score : "—"}
              </span>
            )}
          />
          <Space orientation="vertical" size={6}>
            <Space size={6} wrap>
              <Tag color={meta.tagColor}>{meta.text}</Tag>
              <Typography.Text type="secondary">{meta.tip}</Typography.Text>
            </Space>
            <Typography.Text>
              {available
                ? `参与体检 ${data?.nodes ?? 1} 台 · 平均 ${
                    data?.score ?? 0
                  } 分 · 最低 ${data?.min_name || "—"} ${data?.min_score ?? 0} 分`
                : "尚未取得体检分值"}
            </Typography.Text>
            <Space size={[4, 4]} wrap>
              <Tag color="red">必须处理 {data?.error ?? 0}</Tag>
              <Tag color="orange">建议处理 {data?.warning ?? 0}</Tag>
              {data?.failed ? (
                <Tag color="red">{data.failed} 台采集失败</Tag>
              ) : null}
            </Space>
            {/* 展示的是上一次体检结果，把完成时间说清楚，避免被当成实时值 */}
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {data?.collected_at
                ? `体检完成于 ${formatDateTime(data.collected_at)}（后台每小时自动体检一次；需要立即更新请在卡片上点「重新体检」）`
                : "尚无体检记录（后台每小时自动体检一次）"}
            </Typography.Text>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              等级取最低分节点（木桶口径），平均分不含采集失败的节点
            </Typography.Text>
          </Space>
        </Space>
        <Table
          rowKey={(record) => record.uuid || "local"}
          size="small"
          columns={nodeColumns}
          dataSource={nodes?.items ?? []}
          loading={loading}
          pagination={false}
          scroll={{ x: 640 }}
        />
      </Space>
    </Modal>
  );
}
