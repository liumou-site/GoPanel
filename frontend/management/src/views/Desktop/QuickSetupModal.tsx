/**
 * 远程桌面一键快捷配置弹窗。
 *
 * 两步式：先拉取预检计划（发行版 / 组件已装状态 / 将执行的命令 / 风险提示）供确认，
 * 确认后创建后台任务并复用共享的 TaskProgress 实时展示日志；完成后回调刷新页面状态。
 */

import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  Alert,
  Button,
  Collapse,
  Modal,
  Space,
  Spin,
  Tag,
  Typography,
  message,
} from "antd";
import {
  CheckCircleFilled,
  ExclamationCircleFilled,
  ShopOutlined,
  WarningFilled,
} from "@ant-design/icons";
import TaskProgress from "@/components/TaskProgress";
import { createDesktopSetupTask, getDesktopSetupPlan } from "@/api/desktop";
import type { DesktopSetupPlan as Plan } from "@/types/desktop/response";
import { reportError, taskFailureMessage } from "@/utils/error";

const { Text } = Typography;

interface Props {
  /** 是否打开 */
  open: boolean;
  /** 关闭弹窗（任务转后台继续执行） */
  onClose: () => void;
  /** 配置完成后刷新页面状态 */
  onDone: () => void;
}

export default function QuickSetupModal({ open, onClose, onDone }: Props) {
  const navigate = useNavigate();
  const [plan, setPlan] = useState<Plan | null>(null);
  const [loading, setLoading] = useState(false);
  const [taskId, setTaskId] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  // 打开且尚未进入任务态时拉取计划
  useEffect(() => {
    if (!open || taskId) return;
    setLoading(true);
    getDesktopSetupPlan()
      .then(setPlan)
      .catch((e) => message.error(reportError(e, "读取配置计划失败")))
      .finally(() => setLoading(false));
  }, [open, taskId]);

  // 关闭时复位（任务转后台继续执行，不随弹窗销毁）
  useEffect(() => {
    if (!open) {
      setPlan(null);
      setTaskId(null);
    }
  }, [open]);

  const start = async () => {
    setSubmitting(true);
    try {
      const res = await createDesktopSetupTask();
      setTaskId(res.task_id);
    } catch (e) {
      message.error(reportError(e, "创建配置任务失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const footer = taskId
    ? null
    : plan && !plan.supported
      ? [
          <Button key="close" onClick={onClose}>
            关闭
          </Button>,
        ]
      : [
          <Button key="cancel" onClick={onClose}>
            取消
          </Button>,
          <Button
            key="ok"
            type="primary"
            loading={submitting}
            disabled={!plan || !plan.supported}
            onClick={start}
          >
            确认并配置
          </Button>,
        ];

  return (
    <Modal
      title="远程桌面一键快捷配置"
      open={open}
      onCancel={onClose}
      footer={footer}
      width={720}
      destroyOnHidden
      mask={{ closable: false }}
    >
      {taskId ? (
        <TaskProgress
          taskId={taskId}
          subject="配置"
          runningHint="正在后台安装依赖并配置服务，可关闭窗口稍后在「任务中心」查看"
          onSuccess={() => {
            message.success("快捷配置已完成");
            onDone();
          }}
          onFail={(task) => message.error(taskFailureMessage(task))}
        />
      ) : loading ? (
        <div style={{ textAlign: "center", padding: 32 }}>
          <Spin />
        </div>
      ) : plan ? (
        <Space orientation="vertical" size={16} style={{ width: "100%" }}>
          <Alert
            type={plan.supported ? "info" : "warning"}
            showIcon
            title={
              plan.supported ? "当前环境支持快捷配置" : "当前环境不支持快捷配置"
            }
            description={!plan.supported ? plan.reason : undefined}
          />

          <div>
            <Text type="secondary">发行版：</Text>
            <Text>{plan.os_name || plan.os_family}</Text>
            <Text type="secondary">　·　root：</Text>
            <Text>{plan.root ? "是" : "否"}</Text>
            {plan.config_file && (
              <>
                <Text type="secondary">　·　配置：</Text>
                <Text className="pm-mono">{plan.config_file}</Text>
              </>
            )}
          </div>

          <Space orientation="vertical" size={10} style={{ width: "100%" }}>
            {plan.components.map((c) => (
              <div key={c.key} className="desktop-setup-comp">
                <Space size={8}>
                  <span className="desktop-setup-comp-label">{c.label}</span>
                  {c.installed ? (
                    <Tag color="success" icon={<CheckCircleFilled />}>
                      已满足
                    </Tag>
                  ) : (
                    <Tag color="warning" icon={<WarningFilled />}>
                      待安装
                    </Tag>
                  )}
                </Space>
                <div className="desktop-setup-comp-desc">{c.description}</div>
                {/* 商店提供的组件（如 guacd）：不给安装命令，引导去应用商店 */}
                {c.store_ident && !c.installed ? (
                  <Button
                    size="small"
                    type="primary"
                    ghost
                    icon={<ShopOutlined />}
                    onClick={() =>
                      navigate(`/manager/store?ident=${c.store_ident}`)
                    }
                  >
                    前往应用商店安装
                  </Button>
                ) : c.commands?.length ? (
                  <Collapse
                    size="small"
                    className="desktop-setup-comp-cmds"
                    items={[
                      {
                        key: "c",
                        label: "查看将执行的命令",
                        children: (
                          <pre className="pm-mono desktop-setup-cmd">
                            {c.commands.join("\n")}
                          </pre>
                        ),
                      },
                    ]}
                  />
                ) : null}
              </div>
            ))}
          </Space>

          {plan.warnings && plan.warnings.length > 0 && (
            <Alert
              type="warning"
              showIcon
              icon={<ExclamationCircleFilled />}
              title="风险提示"
              description={
                <ul className="desktop-setup-warn">
                  {plan.warnings.map((w, i) => (
                    <li key={i}>{w}</li>
                  ))}
                </ul>
              }
            />
          )}
        </Space>
      ) : null}
    </Modal>
  );
}
