/**
 * SSHFS 检查结果分步弹窗：后端 steps 原文直出（✓/✗ + 步骤名 + 原因），
 * 不做任何改写 / 映射 / 归纳——错误原因一律来自后端（对齐上游 sshfs-go）。
 */
import { Button, Modal, theme } from "antd";
import { CheckCircleFilled, CloseCircleFilled } from "@ant-design/icons";
import type { SSHFSCheckStep } from "@/types/sshfs";
import { useStatusColors } from "@/hooks/useStatusColors";

function StepItem({ step }: { step: SSHFSCheckStep }) {
  const { success, error, successText, errorText } = useStatusColors();
  return (
    <div style={{ display: "flex", alignItems: "baseline", gap: 8 }}>
      {step.ok ? (
        <CheckCircleFilled style={{ color: success, fontSize: 14 }} />
      ) : (
        <CloseCircleFilled style={{ color: error, fontSize: 14 }} />
      )}
      <span style={{ flex: "none", fontWeight: 500 }}>{step.label}</span>
      {step.reason ? (
        <span
          style={{
            minWidth: 0,
            wordBreak: "break-all",
            whiteSpace: "pre-wrap",
            fontFamily:
              '"SFMono-Regular", Consolas, "Liberation Mono", Menlo, monospace',
            fontSize: 12,
            color: step.ok ? successText : errorText,
          }}
        >
          {step.reason}
        </span>
      ) : null}
    </div>
  );
}

interface Props {
  open: boolean;
  /** 配置名（弹窗标题用） */
  name: string;
  steps: SSHFSCheckStep[];
  onClose: () => void;
}

export default function SshfsCheckResultModal({
  open,
  name,
  steps,
  onClose,
}: Props) {
  const { token } = theme.useToken();
  return (
    <Modal
      open={open}
      title={name ? `检查结果：${name}` : "检查结果"}
      width={640}
      onCancel={onClose}
      footer={
        <Button type="primary" onClick={onClose}>
          关闭
        </Button>
      }
    >
      <div
        style={{
          display: "flex",
          flexDirection: "column",
          gap: 8,
          padding: 12,
          border: `1px solid ${token.colorBorderSecondary}`,
          borderRadius: 8,
          background: token.colorFillQuaternary,
        }}
      >
        {steps.map((s, i) => (
          <StepItem key={`${s.name}-${i}`} step={s} />
        ))}
      </div>
    </Modal>
  );
}
