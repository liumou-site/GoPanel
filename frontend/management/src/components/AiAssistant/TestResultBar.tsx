/** 配置弹窗「测试连接」结果条：耗时、模型数、所选模型可用性与可读错误 */
import { Alert, Tag, Typography } from "antd";
import type { AiTestResult } from "@/types/ai";

interface Props {
  result: AiTestResult | null;
}

export default function TestResultBar({ result }: Props) {
  if (!result) return null;
  return (
    <Alert
      className="ai-test-result"
      type={result.ok ? "success" : "error"}
      showIcon
      message={result.ok ? "连接成功" : "连接失败"}
      description={
        <div className="ai-test-detail">
          <span>耗时 {result.latency_ms} ms</span>
          <span>可用模型 {result.model_count} 个</span>
          <Tag color={result.model_available ? "green" : "orange"}>
            {result.model_available ? "所选模型可用" : "模型不在清单中"}
          </Tag>
          <Typography.Paragraph className="ai-test-message">
            {result.message}
          </Typography.Paragraph>
        </div>
      }
    />
  );
}
