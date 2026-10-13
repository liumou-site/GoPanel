/**
 * 自定义 DNS — 连通性检测结果展示（由 DnsTab 在检测后渲染）。
 * 仅负责结果区展示，不含请求逻辑。
 */
import { Space, Tag, Typography } from "antd";
import type { DnsTestResponse } from "@/types/manager/settings/config_files";

interface DnsTestResultProps {
  /** 检测结果（含域名与各服务器明细） */
  result: DnsTestResponse;
}

export default function DnsTestResult({ result }: DnsTestResultProps) {
  return (
    <div style={{ marginTop: 8 }}>
      <Typography.Text strong>检测结果（解析 {result.domain}）</Typography.Text>
      <div style={{ marginTop: 8 }}>
        {result.results.map((r) => (
          <div key={r.server} style={{ marginBottom: 8 }}>
            <Space wrap>
              <Tag color={r.ok ? "success" : "error"}>{r.server}</Tag>
              {r.ok ? (
                <Typography.Text type="success">
                  连通 · {r.latency_ms}ms · {r.answers.join(" / ")}
                </Typography.Text>
              ) : (
                <Typography.Text type="danger">
                  失败 · {r.latency_ms}ms · {r.error}
                </Typography.Text>
              )}
            </Space>
          </div>
        ))}
      </div>
    </div>
  );
}
