/**
 * 零依赖安全排版渲染器：React 自动转义文本，不使用 dangerouslySetInnerHTML。
 * 仅支持标题 / 列表 / 引用 / 粗体 / 行内代码 / 围栏代码块；
 * gopanel-cmd 围栏渲染为占位提示（命令由下方审批卡片展示，不暴露原始 JSON）。
 */
import { memo, type ReactNode } from "react";

interface Props {
  text: string;
}

/** memo：历史消息内容不变时不重新解析 Markdown（流式回答只更新当前一条） */
function MarkdownView({ text }: Props) {
  return <div className="ai-md">{renderBlocks(text)}</div>;
}

export default memo(MarkdownView);

function renderBlocks(text: string): ReactNode[] {
  const blocks: ReactNode[] = [];
  let code: string[] = [];
  let lang = "";
  let inCode = false;
  text.split("\n").forEach((line, index) => {
    const trimmed = line.trim();
    if (trimmed.startsWith("```")) {
      if (inCode) {
        blocks.push(renderCode(code.join("\n"), lang, `code-${index}`));
        code = [];
        lang = "";
        inCode = false;
      } else {
        lang = trimmed.slice(3).trim();
        inCode = true;
      }
      return;
    }
    if (inCode) {
      code.push(line);
      return;
    }
    blocks.push(renderLine(trimmed, `line-${index}`));
  });
  if (inCode) blocks.push(renderCode(code.join("\n"), lang, "code-tail"));
  return blocks;
}

function renderCode(content: string, lang: string, key: string): ReactNode {
  if (lang === "gopanel-cmd") {
    return (
      <div key={key} className="ai-md-cmd-hint">
        已生成命令建议，请在下方卡片中确认后执行
      </div>
    );
  }
  return (
    <pre key={key} className="ai-md-code">
      <code>{content}</code>
    </pre>
  );
}

function renderLine(line: string, key: string): ReactNode {
  if (!line) return <div key={key} className="ai-md-gap" />;
  const heading = /^(#{1,6})\s+(.*)$/.exec(line);
  if (heading) {
    return (
      <div key={key} className="ai-md-heading">
        {renderInline(heading[2])}
      </div>
    );
  }
  if (/^([-*]|\d+\.)\s+/.test(line)) {
    return (
      <div key={key} className="ai-md-li">
        {renderInline(line.replace(/^([-*]|\d+\.)\s+/, ""))}
      </div>
    );
  }
  if (line.startsWith(">")) {
    return (
      <div key={key} className="ai-md-quote">
        {renderInline(line.replace(/^>\s?/, ""))}
      </div>
    );
  }
  return (
    <p key={key} className="ai-md-p">
      {renderInline(line)}
    </p>
  );
}

function renderInline(text: string): ReactNode[] {
  return text.split(/(\*\*[^*]+\*\*|`[^`]+`)/g).map((part, index) => {
    if (part.startsWith("**") && part.endsWith("**")) {
      return <strong key={index}>{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith("`") && part.endsWith("`")) {
      return <code key={index}>{part.slice(1, -1)}</code>;
    }
    return <span key={index}>{part}</span>;
  });
}
