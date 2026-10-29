/**
 * 首页体检总分卡片
 *
 * 单独成组件而不是塞进 StatCards：StatCards 的每一项都是「资源数量」（整数 + 图标），
 * 而体检卡片要展示的是「分值 + 等级 + 最差的那台」，还带自己的加载/失败语义。
 * 硬塞进同一份配置会把手感不同的两种卡片压成同一种样子。
 *
 * 数据来自 GET /dashboard/check（与体检页 /system/check/nodes 同源汇总），
 * 点击进入「主机管理 → 系统体检」看逐条明细。
 */

import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Card, Progress, Space, Tag, Typography } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import { getDashboardCheck } from "@/api";
import type { DashboardCheckSummary } from "@/types/dashboard/response";
import { reportError } from "@/utils/error";
import { gradeOf } from "@/views/SystemCheck/grade";

/** 体检页路由（点击卡片跳转） */
const CHECK_ROUTE = "/manager/system-check";

export default function CheckCard() {
  const navigate = useNavigate();
  const [data, setData] = useState<DashboardCheckSummary | null>(null);
  const [loading, setLoading] = useState(true);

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
    <Card
      size="small"
      loading={loading}
      hoverable
      onClick={() => navigate(CHECK_ROUTE)}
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
          size={72}
          percent={available ? (data?.score ?? 0) : 0}
          strokeColor={meta.color}
          format={() => (
            <span style={{ fontSize: 18, fontWeight: 600 }}>
              {available ? data?.score : "—"}
            </span>
          )}
        />
        <Space direction="vertical" size={2}>
          <Typography.Text type="secondary">
            {available
              ? `${data?.nodes ?? 1} 台参与体检${
                  data?.failed ? `，${data.failed} 台采集失败` : ""
                }`
              : "尚未取得体检分值"}
          </Typography.Text>
          {available ? (
            <Typography.Text style={{ fontSize: 12 }}>
              最差：{data?.min_name || "—"} {data?.min_score ?? 0} 分
            </Typography.Text>
          ) : null}
          <Space size={4}>
            <Tag color="red">必须处理 {data?.error ?? 0}</Tag>
            <Tag color="orange">建议处理 {data?.warning ?? 0}</Tag>
          </Space>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            点击查看逐条体检明细
          </Typography.Text>
        </Space>
      </Space>
    </Card>
  );
}
