/**
 * 上游原始响应区（自 MirrorSourcesCard 拆分）。
 *
 * 成功失败都展示，不替用户归纳「成功 / 失败」：后端把 raw_response / raw_error
 * 原样带回来，这里只负责排版 —— 用户要能自己看到上游到底回了什么
 * （结构变了？HTML 错误页？限流？）。
 */
import { Alert, Space, Tag, Typography } from "antd";
import type { DockerMirrorSourcesView } from "@/types/docker/response";

export default function MirrorRawResponse({
  view,
  ifaceError,
}: {
  view: DockerMirrorSourcesView | null;
  /** 接口级失败原文（后端连原始响应都没给出时才有值） */
  ifaceError: string;
}) {
  return (
    <div>
      <Space wrap size={8} style={{ marginBottom: 6 }}>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          上游原始响应
        </Typography.Text>
        {view?.upstream_url ? (
          <Typography.Text code style={{ fontSize: 12 }}>
            GET {view.upstream_url}
          </Typography.Text>
        ) : null}
        {view?.upstream_status ? <Tag>HTTP {view.upstream_status}</Tag> : null}
        {view?.from_cache ? <Tag color="orange">取自缓存</Tag> : null}
      </Space>
      {ifaceError ? (
        <Alert
          type="error"
          showIcon
          message="面板接口返回的原始错误"
          description={<pre className="mirror-raw-pre">{ifaceError}</pre>}
        />
      ) : null}
      {view?.raw_error ? (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 8 }}
          message="上游返回的原始错误"
          description={<pre className="mirror-raw-pre">{view.raw_error}</pre>}
        />
      ) : null}
      {view?.raw_response ? (
        <pre className="mirror-raw-pre">{view.raw_response}</pre>
      ) : (
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          （本次没有拿到上游响应正文）
        </Typography.Text>
      )}
    </div>
  );
}
