/** 规则体检面板：一键检查现有规则列表（重复 / 宽放行 / 永不生效 / 已配置未生效） */
import { useState } from "react";
import { Alert, Button, Empty, Space, Table, Tag, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import { checkFirewallRules, checkFirewallRulesAt } from "@/api/firewall";
import type {
  FirewallRule,
  FirewallRuleCheckResult,
  FirewallRuleIssue,
} from "@/types/firewall/response";
import { reportError } from "@/utils/error";

interface Props {
  /** 防火墙后端实现标识（必填） */
  backend: string;
  /** 综合视图下的目标节点 UUID（空串 = 本机；undefined = 单节点模式，按当前节点） */
  nodeUuid?: string;
  /** 当前实现是否可读取规则 */
  disabled?: boolean;
}

const columns: ColumnsType<FirewallRuleIssue> = [
  {
    title: "级别",
    dataIndex: "level",
    width: 90,
    render: (v: string) =>
      v === "warning" ? (
        <Tag color="orange">需关注</Tag>
      ) : (
        <Tag color="blue">提示</Tag>
      ),
  },
  { title: "问题", dataIndex: "title" },
  {
    title: "说明",
    dataIndex: "detail",
    render: (v: string, issue) => (
      <div>
        <div>{v}</div>
        <div className="fw-check-suggestion">建议：{issue.suggestion}</div>
      </div>
    ),
  },
  {
    title: "涉及规则",
    width: 260,
    render: (_, issue) => (
      <Space direction="vertical" size={0}>
        {issue.rules.map((rule: FirewallRule) => (
          <span key={rule.id || rule.raw} className="fw-check-rule">
            {rule.id}
            {rule.port ? `　端口 ${rule.port}` : ""}
          </span>
        ))}
      </Space>
    ),
  },
];

export default function RulesCheckPanel({
  backend,
  nodeUuid,
  disabled,
}: Props) {
  const [result, setResult] = useState<FirewallRuleCheckResult | null>(null);
  const [checking, setChecking] = useState(false);

  const run = async () => {
    setChecking(true);
    try {
      const params = {
        // 综合视图下各节点实现可能不同：远端留空自探测，本机沿用当前实现
        backend: nodeUuid ? undefined : backend || undefined,
      };
      const res = nodeUuid
        ? await checkFirewallRulesAt(nodeUuid, params)
        : await checkFirewallRules(params);
      setResult(res);
    } catch (err) {
      message.error(reportError(err, "检查防火墙规则失败"));
    } finally {
      setChecking(false);
    }
  };

  const issues = result?.issues || [];
  // Docker 自动规则（DOCKER 链 / 网桥 / Docker 网段）后端已跳过体检，
  // 这里说明跳过了多少条，避免「共检查 N 条」与规则列表条数对不上引起误解
  const skippedText = result?.skipped_docker
    ? `，已跳过 ${result.skipped_docker} 条 Docker 自动规则`
    : "";

  return (
    <div>
      <Space className="fw-check-toolbar">
        <Button
          type="primary"
          icon={<SafetyCertificateOutlined />}
          loading={checking}
          disabled={disabled}
          onClick={run}
        >
          开始检查
        </Button>
        <span className="fw-check-hint">检查行为只读，不会修改任何规则</span>
      </Space>
      {result && result.healthy && (
        <Alert
          type="success"
          showIcon
          className="fw-check-alert"
          message={`未发现问题（共检查 ${result.total} 条规则${skippedText}）`}
        />
      )}
      {result && !result.healthy && (
        <Alert
          type="warning"
          showIcon
          className="fw-check-alert"
          message={`发现 ${issues.length} 类问题（共检查 ${result.total} 条规则${skippedText}）`}
        />
      )}
      {result ? (
        <Table<FirewallRuleIssue>
          rowKey={(record) => record.code + record.title}
          columns={columns}
          dataSource={issues}
          pagination={false}
          scroll={{ x: 900 }}
          locale={{ emptyText: "本次检查未发现问题" }}
        />
      ) : (
        <Empty description="点击「开始检查」体检当前规则列表" />
      )}
    </div>
  );
}
