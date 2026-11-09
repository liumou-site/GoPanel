/**
 * 上下文附加条：面板概览 / 受限日志文件 / 当前终端输出。
 * 全部由用户手动点选，默认不自动附带，并明确提示脱敏。
 */
import { useState } from "react";
import { Button, Input, Tag, Typography, message } from "antd";
import {
  CodeOutlined,
  DatabaseOutlined,
  FileTextOutlined,
} from "@ant-design/icons";
import { getAiFileContext, getAiPanelContext } from "@/api/ai";
import { getRecentTerminalOutput } from "@/utils/terminalBuffer";
import { reportError } from "@/utils/error";
import type { AiContextItem } from "@/types/ai";

const { Text } = Typography;

interface Props {
  contexts: AiContextItem[];
  onAdd: (item: AiContextItem) => void;
  onRemove: (index: number) => void;
}

export default function ContextPicker({ contexts, onAdd, onRemove }: Props) {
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
      <div className="ai-context-pills">
        <Button
          size="small"
          icon={<DatabaseOutlined />}
          onClick={() => void addPanel()}
        >
          面板概览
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
      {contexts.length > 0 && (
        <Text type="secondary" className="ai-context-hint">
          附加内容将发送给 AI 服务，请确认其中不含密钥等敏感信息
        </Text>
      )}
    </div>
  );
}
