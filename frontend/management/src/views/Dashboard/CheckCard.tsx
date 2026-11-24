/**
 * 首页体检卡片
 *
 * 单独成组件而不是塞进 StatCards：StatCards 的每一项都是「资源数量」（整数 + 图标），
 * 而体检卡片要展示的是「分值 + 等级 + 待处理条数」，还带自己的加载/失败语义。
 * 硬塞进同一份配置会把手感不同的两种卡片压成同一种样子。
 *
 * 卡面只放「一眼要不要处理」的信息：分值、等级、必须/建议处理条数，以及
 * **体检完成时间**。数据来自 GET /dashboard/check —— 该接口默认返回上一次
 * 体检结果（服务端快照，跨重启保留），进首页不再触发采集；要看最新状态点
 * 右上角「重新体检」（POST /dashboard/check）。
 */

import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  Button,
  Card,
  Progress,
  Space,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, SafetyCertificateOutlined } from "@ant-design/icons";
import { getDashboardCheck, refreshDashboardCheck } from "@/api";
import type { DashboardCheckSummary } from "@/types/dashboard/response";
import { reportError } from "@/utils/error";
import { formatDateTime } from "@/utils/format";
import { gradeOf } from "@/views/SystemCheck/grade";
import CheckModal from "./CheckModal";

/** 体检页路由（弹窗里「查看逐条明细」的出口） */
const CHECK_ROUTE = "/manager/system-check";

export default function CheckCard() {
  const navigate = useNavigate();
  const [data, setData] = useState<DashboardCheckSummary | null>(null);
  const [loading, setLoading] = useState(true);
  /** 手动重新体检进行中（采集可能要等受管节点回话） */
  const [refreshing, setRefreshing] = useState(false);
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

  const refresh = async () => {
    setRefreshing(true);
    try {
      setData(await refreshDashboardCheck());
      message.success("体检完成");
    } catch (e) {
      message.error(reportError(e, "重新体检失败"));
    } finally {
      setRefreshing(false);
    }
  };

  const meta = gradeOf(data?.grade);
  const available = Boolean(data?.available);

  return (
    <>
      <Card
        size="small"
        loading={loading}
        hoverable
        className="dashboard-pair-card"
        onClick={() => setOpen(true)}
        // 整卡点击打开明细：键盘/读屏用户也能知道这张卡的作用
        role="button"
        tabIndex={0}
        aria-label="查看完整体检数据"
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            setOpen(true);
          }
        }}
        style={{ cursor: "pointer" }}
        title={
          <Space size={6}>
            <SafetyCertificateOutlined />
            体检总分
          </Space>
        }
        extra={
          <Space size={4}>
            <Tag color={meta.tagColor}>{meta.text}</Tag>
            <Tooltip title="重新体检：采集本机与受管节点的最新状态">
              <Button
                size="small"
                type="text"
                icon={<ReloadOutlined />}
                loading={refreshing}
                onClick={(e) => {
                  // 卡片整体点击会打开弹窗，按钮只做重新体检
                  e.stopPropagation();
                  void refresh();
                }}
              />
            </Tooltip>
          </Space>
        }
      >
        <Space size={16} align="center" wrap>
          <Progress
            type="circle"
            size={52}
            percent={available ? (data?.score ?? 0) : 0}
            strokeColor={meta.color}
            format={() => (
              <span style={{ fontSize: 14, fontWeight: 600 }}>
                {available ? data?.score : "—"}
              </span>
            )}
          />
          <Space orientation="vertical" size={2}>
            <Space size={[4, 4]} wrap>
              <Tag color="red">必须处理 {data?.error ?? 0}</Tag>
              <Tag color="orange">建议处理 {data?.warning ?? 0}</Tag>
              {/* 采集失败是另一类告警（节点掉线而不是主机有问题），有才露出来 */}
              {data?.failed ? (
                <Tag color="red">{data.failed} 台采集失败</Tag>
              ) : null}
            </Space>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {data?.collected_at
                ? `体检完成于 ${formatDateTime(data.collected_at, "MM-DD HH:mm")}`
                : "尚无体检记录"}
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
