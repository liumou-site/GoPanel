/**
 * 节点注册命令弹窗
 *
 * 展示「在子节点上执行即可接入」的整条命令：地址取当前访问地址，
 * 令牌是主节点刚签发的一次性明文。关掉后令牌无法再读，只能重新签发，
 * 因此这里必须把「只能看一次」讲到显眼位置。
 *
 * 两种用法：
 *   - 工具栏「生成注册命令」：nodeName 为空，命令面向一台尚未接入的新节点；
 *   - 行内「注册命令」：nodeName 为已注册节点，语义是重新签发并重发命令。
 */
import { Alert, Button, Modal, Popconfirm, Space, Tag, Typography } from "antd";
import CopyButton from "@/components/CopyButton";
import { buildNodeJoinCommand } from "@/utils/panelURL";
import "./hostnodes.css";

interface NodeJoinModalProps {
  /** 弹窗是否打开（必填） */
  open: boolean;
  /** 目标节点名称（可选；为空表示面向尚未接入的新节点签发） */
  nodeName?: string;
  /** 主节点访问地址（当前浏览器访问的面板地址，必填） */
  master: string;
  /** 一次性令牌明文；为空表示本次会话已丢失，需重新签发 */
  token: string;
  /** 重新签发中（按钮 loading） */
  issuing: boolean;
  /** 重新签发令牌（旧令牌立即失效） */
  onIssue: () => void;
  /** 关闭回调（必填） */
  onClose: () => void;
}

export default function NodeJoinModal({
  open,
  nodeName,
  master,
  token,
  issuing,
  onIssue,
  onClose,
}: NodeJoinModalProps) {
  const command = token ? buildNodeJoinCommand(master, token) : "";

  return (
    <Modal
      title="节点注册命令"
      open={open}
      onCancel={onClose}
      onOk={onClose}
      okText="完成"
      cancelButtonProps={{ style: { display: "none" } }}
      width={640}
    >
      {token ? (
        <Alert
          type="warning"
          showIcon
          message="令牌只显示这一次"
          description="服务端只保存密文，关闭弹窗后无法再次查看；遗失请重新生成注册命令。"
          style={{ marginBottom: 16 }}
        />
      ) : (
        <Alert
          type="info"
          message="该节点的令牌已不可见"
          description="令牌只在签发的那一刻明文返回。重新签发可生成新的注册命令，但子节点上的旧令牌会立即失效。"
          style={{ marginBottom: 16 }}
          action={
            <Popconfirm
              title="重新签发令牌？"
              description="子节点上的旧令牌立即失效，需用新命令重新接入。"
              onConfirm={onIssue}
            >
              <Button size="small" type="primary" loading={issuing}>
                重新签发并生成命令
              </Button>
            </Popconfirm>
          }
        />
      )}

      <div className="hostnode-join-section">
        <div className="hostnode-join-label">
          {nodeName ? (
            <>
              在节点 <b>{nodeName}</b> 上执行
            </>
          ) : (
            <>在新节点上执行</>
          )}
          <Tag color="blue">主节点：{master}</Tag>
        </div>
        {command ? (
          <div className="hostnode-join-cmd">
            <Typography.Text code className="hostnode-join-cmd-text">
              {command}
            </Typography.Text>
            <CopyButton getText={() => command} label="注册命令" size="small" />
          </div>
        ) : (
          <div className="hostnode-join-cmd hostnode-join-cmd-empty">
            先重新签发令牌，才能生成含令牌的完整注册命令
          </div>
        )}
      </div>

      {token && (
        <div className="hostnode-join-section">
          <div className="hostnode-join-label">接入令牌（手工方式用）</div>
          <div className="hostnode-token-box">
            <Typography.Text code className="hostnode-token-text">
              {token}
            </Typography.Text>
            <CopyButton getText={() => token} label="接入令牌" size="small" />
          </div>
        </div>
      )}

      <Space direction="vertical" size={2} className="hostnode-join-steps">
        <span>
          1. 若子节点未装面板，先按官方脚本安装（二进制名即命令里的 gopanel）。
        </span>
        <span>
          2. 在子节点执行上面的命令；节点会把自己注册到主节点并出现在下方列表。
          也可登录子节点面板，到「主机节点 → 本机接入」粘贴同样的地址与令牌。
        </span>
        <span>3. 节点执行后状态变为「在线」即接入成功。</span>
      </Space>
    </Modal>
  );
}
