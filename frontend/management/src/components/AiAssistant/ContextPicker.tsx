/**
 * 上下文附加条：面板概览 / 受限日志文件 / 当前终端输出。
 * 面板概览与环境信息默认由后端随每轮对话自动注入（可开关）；
 * 其余上下文仍需用户手动点选，并明确提示脱敏。
 */
import { useState } from "react";
import { Button, Input, Switch, Tag, Tooltip, Typography, message } from "antd";
import {
  CodeOutlined,
  DatabaseOutlined,
  FileTextOutlined,
  QuestionCircleOutlined,
} from "@ant-design/icons";
import { getAiFileContext, getAiPanelContext } from "@/api/ai";
import { getRecentTerminalOutput } from "@/utils/terminalBuffer";
import { reportError } from "@/utils/error";
import type { AiContextItem } from "@/types/ai";

const { Text } = Typography;

interface Props {
  contexts: AiContextItem[];
  autoContext: boolean;
  onAdd: (item: AiContextItem) => void;
  onRemove: (index: number) => void;
  onToggleAuto: (enabled: boolean) => void;
}

export default function ContextPicker({
  contexts,
  autoContext,
  onAdd,
  onRemove,
  onToggleAuto,
}: Props) {
  const [fileOpen, setFileOpen] = useState(false);
  const [path, setPath] = useState("/var/log/syslog");
  const [loading, setLoading] = useState(false);

  const addPanel = async () => {
    try {
      const view = await getAiPanelContext();
      onAdd({
        kind: "panel",
        label: "面板概览",
        content: `${view.summary}\n${view.lines.join("\n")}`,
      });
    } catch (err) {
      message.error(reportError(err, "读取面板概览失败"));
    }
  };

  const addTerminal = () => {
    const output = getRecentTerminalOutput();
    if (!output) {
      message.warning("暂无终端输出，请先打开网页终端执行操作");
      return;
    }
    onAdd({ kind: "terminal", label: "当前终端输出", content: output });
  };

  const addFile = async () => {
    const target = path.trim();
    if (!target) return;
    setLoading(true);
    try {
      const view = await getAiFileContext({ path: target, lines: 200 });
      onAdd({
        kind: "file",
        label: `文件 ${view.path}`,
        content: view.content,
      });
      message.success(
        view.truncated
          ? "已附加文件末尾内容（超出部分已截断）"
          : "已附加文件内容",
      );
      setFileOpen(false);
    } catch (err) {
      message.error(reportError(err, "读取文件失败"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="ai-context">
      <div className="ai-context-head">
        <Switch size="small" checked={autoContext} onChange={onToggleAuto} />
        <Text className="ai-context-switch-label">自动附带面板概览</Text>
        <Tooltip title="每轮对话自动附带面板只读快照：资源统计、证书到期 / 节点离线 / 容器异常等明细、站点清单与运行环境。只读统计，不含密码、密钥等凭据。">
          <QuestionCircleOutlined className="ai-context-help" />
        </Tooltip>
      </div>
      <div className="ai-context-pills">
        <Button
          size="small"
          icon={<DatabaseOutlined />}
          disabled={autoContext}
          onClick={() => void addPanel()}
        >
          {autoContext ? "面板概览（自动）" : "面板概览"}
        </Button>
        <Button
          size="small"
          icon={<FileTextOutlined />}
          onClick={() => setFileOpen((prev) => !prev)}
        >
          日志文件
        </Button>
        <Button size="small" icon={<CodeOutlined />} onClick={addTerminal}>
          终端输出
        </Button>
      </div>
      {fileOpen && (
        <div className="ai-context-file">
          <Input
            size="small"
            value={path}
            onChange={(event) => setPath(event.target.value)}
            placeholder="仅支持 /var/log、/etc 与面板受控目录"
            onPressEnter={() => void addFile()}
          />
          <Button
            size="small"
            type="primary"
            loading={loading}
            onClick={() => void addFile()}
          >
            读取
          </Button>
        </div>
      )}
      {contexts.length > 0 && (
        <div className="ai-context-tags">
          {contexts.map((item, index) => (
            <Tag
              key={`${item.kind}-${index}`}
              closable
              color="blue"
              onClose={() => onRemove(index)}
            >
              {item.label}
            </Tag>
          ))}
        </div>
      )}
      {autoContext && (
        <Text type="secondary" className="ai-context-hint">
          已自动附带面板只读概览与当前页面，不含凭据
        </Text>
      )}
      {contexts.length > 0 && (
        <Text type="secondary" className="ai-context-hint">
          附加内容将发送给 AI 服务，请确认其中不含密钥等敏感信息
        </Text>
      )}
    </div>
  );
}
