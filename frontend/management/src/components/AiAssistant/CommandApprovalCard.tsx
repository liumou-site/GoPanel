/** 命令审批卡片：展示命令全文/目录/原因/风险，用户逐条二次确认后才执行 */
import { App, Button, Collapse, Tag } from "antd";
import { CheckOutlined, CloseOutlined, SendOutlined } from "@ant-design/icons";
import type { AiCommandState, AiCommandStatus } from "./useAiAssistant";

interface Props {
  state: AiCommandState;
  /** 是否有对话正在进行（「继续分析」按钮禁用条件） */
  sending: boolean;
  onApprove: (approvalId: string) => Promise<void>;
  onIgnore: (approvalId: string) => void;
  onSend: (text: string) => Promise<void>;
}

const statusMeta: Record<AiCommandStatus, { label: string; color: string }> = {
  pending: { label: "待审批", color: "gold" },
  running: { label: "执行中", color: "blue" },
  success: { label: "执行成功", color: "green" },
  blocked: { label: "已拦截", color: "red" },
  failed: { label: "执行失败", color: "red" },
  ignored: { label: "已忽略", color: "default" },
};

const riskColors: Record<string, string> = {
  low: "green",
  medium: "orange",
  high: "red",
};

export default function CommandApprovalCard({
  state,
  sending,
  onApprove,
  onIgnore,
  onSend,
}: Props) {
  const { suggestion, status, result } = state;
  const meta = statusMeta[status];
  // 静态 Modal.confirm 不在 React 树内、拿不到 ConfigProvider 主题，
  // 这里用 App.useApp() 的 modal 实例，确认弹窗跟随暗/浅主题与圆角等设计令牌
  const { modal } = App.useApp();

  const confirm = () =>
    modal.confirm({
      title: "确认执行该命令？",
      content: (
        <div className="ai-confirm-content">
          <p>命令将在面板宿主机上受控执行，并写入操作审计日志。</p>
          <pre>{suggestion.cmd}</pre>
          <p>
            工作目录：{suggestion.cwd || "默认"} · 风险等级：
            {suggestion.risk}
          </p>
        </div>
      ),
      okText: "确认执行",
      okButtonProps: { danger: suggestion.risk === "high" },
      cancelText: "取消",
      onOk: () => onApprove(suggestion.approval_id),
    });

  const fillBack = () => {
    const output = result?.output || result?.message || "无输出";
    void onSend(
      `命令 \`${suggestion.cmd}\` 的执行结果为「${meta.label}」：\n\`\`\`\n${output}\n\`\`\`\n请根据结果继续分析并给出下一步建议。`,
    );
  };

  return (
    <div className={`ai-cmd-card ai-cmd-${status}`}>
      <div className="ai-cmd-head">
        <span className="ai-cmd-title">命令建议</span>
        <Tag color={riskColors[suggestion.risk] || "orange"}>
          {suggestion.risk} 风险
        </Tag>
        <Tag color={meta.color}>{meta.label}</Tag>
      </div>
      <pre className="ai-cmd-code">{suggestion.cmd}</pre>
      <div className="ai-cmd-meta">
        <span>工作目录：{suggestion.cwd || "默认"}</span>
        <span>{suggestion.reason || "助手未说明原因"}</span>
      </div>
      {status === "pending" && (
        <div className="ai-cmd-actions">
          <Button
            type="primary"
            size="small"
            icon={<CheckOutlined />}
            onClick={confirm}
          >
            批准执行
          </Button>
          <Button
            size="small"
            icon={<CloseOutlined />}
            onClick={() => onIgnore(suggestion.approval_id)}
          >
            忽略
          </Button>
        </div>
      )}
      {result && (
        <Collapse
          ghost
          className="ai-cmd-output"
          items={[
            {
              key: "output",
              label: `${result.message}（${result.cost_ms} ms）`,
              children: <pre>{result.output || "无输出"}</pre>,
            },
          ]}
        />
      )}
      {result && status !== "pending" && status !== "running" && (
        <Button
          type="link"
          size="small"
          icon={<SendOutlined />}
          disabled={sending}
          onClick={fillBack}
        >
          让助手继续分析
        </Button>
      )}
    </div>
  );
}
