/**
 * 首页体检卡片
 *
 * 单独成组件而不是塞进 StatCards：StatCards 的每一项都是「资源数量」（整数 + 图标），
 * 而体检卡片要展示的是「分值 + 等级 + 待处理条数」，还带自己的加载/失败语义。
 * 硬塞进同一份配置会把手感不同的两种卡片压成同一种样子。
 *
 * 卡面只放「一眼要不要处理」的信息：分值、等级、必须/建议处理条数。
 * 「几台参与、谁最低、每台什么情况」这类完整数据放进弹窗（CheckModal），
 * 首页首屏不该被一段说明文字和小字挤满。
 *
 * 数据来自 GET /dashboard/check（与体检页 /system/check/nodes 同源汇总）。
 */

import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Card, Progress, Space, Tag, Typography } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import { getDashboardCheck } from "@/api";
import type { DashboardCheckSummary } from "@/types/dashboard/response";
import { reportError } from "@/utils/error";
import { gradeOf } from "@/views/SystemCheck/grade";
import CheckModal from "./CheckModal";

/** 体检页路由（弹窗里「查看逐条明细」的出口） */
const CHECK_ROUTE = "/manager/system-check";

export default function CheckCard() {
  const navigate = useNavigate();
  const [data, setData] = useState<DashboardCheckSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    getDashboardCheck()
      .then(setData)
      .catch((e) => {
        // 体检卡片失败不影响首页其余部分：只留空态，错误进控制台
        reportError(e, "加载体检总分");
      })
      .finally(() => setLoading(false));
  }, []);

  const meta = gradeOf(data?.grade);
  const available = Boolean(data?.available);

  return (
    <>
      <Card
        size="small"
        loading={loading}
        hoverable
        onClick={() => setOpen(true)}
        style={{ cursor: "pointer" }}
        title={
          <Space size={6}>
            <SafetyCertificateOutlined />
            体检总分
          </Space>
        }
        extra={<Tag color={meta.color}>{meta.text}</Tag>}
      >
        <Space size="large" align="center" wrap>
          <Progress
            type="circle"
            size={64}
            percent={available ? (data?.score ?? 0) : 0}
            strokeColor={meta.color}
            format={() => (
              <span style={{ fontSize: 16, fontWeight: 600 }}>
                {available ? data?.score : "—"}
              </span>
            )}
          />
          <Space orientation="vertical" size={4}>
            <Space size={[4, 4]} wrap>
              <Tag color="red">必须处理 {data?.error ?? 0}</Tag>
              <Tag color="orange">建议处理 {data?.warning ?? 0}</Tag>
              {/* 采集失败是另一类告警（节点掉线而不是主机有问题），有才露出来 */}
              {data?.failed ? (
                <Tag color="red">{data.failed} 台采集失败</Tag>
              ) : null}
            </Space>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              点击查看完整体检数据
            </Typography.Text>
          </Space>
        </Space>
      </Card>
      <CheckModal
        open={open}
        data={data}
        onClose={() => setOpen(false)}
        onOpenDetail={() => {
          setOpen(false);
          navigate(CHECK_ROUTE);
        }}
      />
    </>
  );
}
