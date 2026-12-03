/** 连接测试结果：网络访问与登录认证两行状态。 */
import { Tag, Typography } from "antd";
import type { DockerRegistryTestResult } from "@/types/container/registry";
import {
  REGISTRY_AUTH_STATUS_META,
  REGISTRY_NETWORK_STATUS_META,
} from "./registryMeta";

function TestResultLine({
  label,
  meta,
  detail,
}: {
  label: string;
  meta?: { color: string; text: string };
  detail: string;
}) {
  const current = meta || { color: "default", text: "未检测" };
  return (
    <div className="registry-test-line">
      <Typography.Text strong className="registry-test-line-label">
        {label}
      </Typography.Text>
      <Tag color={current.color}>{current.text}</Tag>
      <Typography.Text type="secondary" className="registry-test-line-detail">
        {detail || "无详细说明"}
      </Typography.Text>
    </div>
  );
}

interface Props {
  result: DockerRegistryTestResult | null;
}

export default function RegistryTestResultPanel({ result }: Props) {
  if (!result) {
    return (
      <div className="registry-test-result">
        <Typography.Text type="secondary">
          点击「测试连接」分别检测网络访问与登录认证，不会保存仓库。
        </Typography.Text>
      </div>
    );
  }
  return (
    <div className="registry-test-result">
      <TestResultLine
        label="网络访问"
        meta={REGISTRY_NETWORK_STATUS_META[result.network_status]}
        detail={result.network_message}
      />
      <TestResultLine
        label="登录认证"
        meta={REGISTRY_AUTH_STATUS_META[result.auth_status]}
        detail={result.auth_message}
      />
    </div>
  );
}
