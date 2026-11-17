/**
 * 体检总分卡：总分 + 等级 + 各维度扣分明细
 *
 * 为什么要维度明细：只有总分时用户知道「不健康」却不知道从哪下手；按维度列出
 * 扣分后，一眼看出「分数丢在磁盘还是防火墙」，与明细表的处理建议前后呼应。
 * 维度由后端算好（本站不重算分数），这里的职责只是把数字摆清楚。
 */

import { Card, Empty, Progress, Space, Tag, Tooltip, Typography } from "antd";
import type { SystemCheckScore } from "@/types/system/response";
import { categoryLabel, gradeOf } from "./grade";

interface CheckScorePanelProps {
  score: SystemCheckScore | null | undefined;
  loading: boolean;
}

export default function CheckScorePanel({
  score,
  loading,
}: CheckScorePanelProps) {
  const meta = gradeOf(score?.grade);
  const available = Boolean(score?.available);

  return (
    <Card
      size="small"
      loading={loading && !score}
      title="体检总分"
      extra={
        <Tooltip title="扣分制：满分 100，按体检项级别扣分，同一类别扣分有上限">
          <Tag color={meta.tagColor}>{meta.text}</Tag>
        </Tooltip>
      }
    >
      {available && score ? (
        <Space size="large" align="center" wrap>
          <Progress
            type="circle"
            size={92}
            percent={score.score}
            strokeColor={meta.color}
            format={(value) => (
              <span style={{ fontSize: 22, fontWeight: 600 }}>{value}</span>
            )}
          />
          <Space orientation="vertical" size={6}>
            <Typography.Text type="secondary">
              共扣 {score.deduction} 分 · {meta.tip}
            </Typography.Text>
            <Space size={[4, 6]} wrap>
              {score.dimensions.map((dim) => (
                <Tooltip
                  key={dim.category}
                  title={
                    dim.capped
                      ? "该类别扣分已封顶，再增同类问题不再降分"
                      : `必须处理 ${dim.error} · 建议处理 ${dim.warning} · 提示 ${dim.info}`
                  }
                >
                  <Tag color={dim.penalty > 0 ? "orange" : "green"}>
                    {categoryLabel(dim.category)} -{dim.penalty}
                  </Tag>
                </Tooltip>
              ))}
            </Space>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              同类问题扣分有上限：挂载点多的机器不会因为数量多而被压低分
            </Typography.Text>
          </Space>
        </Space>
      ) : (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={
            score?.unsupported
              ? "当前系统不支持体检，无法给出分值"
              : "尚未取得体检分值"
          }
        />
      )}
    </Card>
  );
}
