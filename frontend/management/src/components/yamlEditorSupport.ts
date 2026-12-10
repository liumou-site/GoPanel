/** CodeMirror YAML 编辑器的扩展与诊断工具，和 React 组件分离便于控制行数 */
import { EditorState, type Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { linter, type Diagnostic } from "@codemirror/lint";
import { HighlightStyle } from "@codemirror/language";
import { tags } from "@lezer/highlight";
import { parseDocument } from "yaml";

export const yamlHighlightStyle = HighlightStyle.define([
  {
    tag: tags.comment,
    color: "var(--yaml-comment, #6b7280)",
    fontStyle: "italic",
  },
  { tag: tags.propertyName, color: "var(--yaml-key, #0550ae)" },
  { tag: tags.string, color: "var(--yaml-string, #0a7f4f)" },
  {
    tag: [tags.number, tags.bool, tags.null],
    color: "var(--yaml-number, #b45309)",
  },
  {
    tag: [tags.punctuation, tags.operator],
    color: "var(--yaml-punct, #4b5563)",
  },
  { tag: tags.invalid, color: "var(--yaml-invalid, #ff4d4f)" },
]);

export const yamlEditorTheme = EditorView.theme({
  "&": {
    color: "var(--text-1)",
    backgroundColor: "transparent",
    fontSize: "13px",
  },
  ".cm-content": {
    fontFamily: "Menlo, Consolas, 'Courier New', monospace",
    padding: "10px 0",
    caretColor: "var(--ant-color-primary, #1677ff)",
  },
  ".cm-gutters": {
    backgroundColor: "transparent",
    color: "var(--text-3)",
    border: "none",
  },
  ".cm-activeLine": {
    backgroundColor: "var(--code-bg)",
  },
  ".cm-activeLineGutter": {
    backgroundColor: "transparent",
    color: "var(--text-1)",
  },
  ".cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection":
    {
      backgroundColor: "rgba(22, 119, 255, 0.18) !important",
    },
  ".cm-cursor": {
    borderLeftColor: "var(--ant-color-primary, #1677ff)",
  },
  ".cm-tooltip": {
    backgroundColor: "var(--modal-bg-strong)",
    color: "var(--text-1)",
    border: "1px solid var(--glass-border)",
  },
  ".cm-tooltip-autocomplete > ul > li[aria-selected]": {
    backgroundColor: "var(--code-bg)",
    color: "var(--text-1)",
  },
  ".cm-panels": {
    backgroundColor: "var(--glass-bg-strong)",
    color: "var(--text-1)",
  },
  ".cm-foldPlaceholder": {
    backgroundColor: "var(--code-bg)",
    border: "none",
    color: "var(--text-3)",
  },
});

/** 只读状态用 Compartment 动态切换，避免切换编辑模式时重建编辑器丢失滚动位置 */
export function readOnlyExtensions(readOnly: boolean): Extension[] {
  return [EditorState.readOnly.of(readOnly), EditorView.editable.of(!readOnly)];
}

/** 将 yaml 解析器的字符偏移转成 CodeMirror 诊断，错误与警告都保留 */
export function diagnoseYaml(state: EditorState): Diagnostic[] {
  const text = state.doc.toString();
  if (!text.trim()) return [];
  const parsed = parseDocument(text);
  const issues = [
    ...parsed.errors.map((error) => ({ error, severity: "error" as const })),
    ...parsed.warnings.map((error) => ({
      error,
      severity: "warning" as const,
    })),
  ];
  return issues.map(({ error, severity }) => {
    const from = Math.min(error.pos[0], Math.max(0, state.doc.length - 1));
    const to = Math.max(from + 1, Math.min(error.pos[1], state.doc.length));
    return { from, to, severity, message: error.message };
  });
}

/** 轻量状态栏统计：只数错误/警告，不重复为每个字符创建诊断对象 */
export function summarizeYaml(text: string) {
  if (!text.trim()) return { errors: 0, warnings: 0 };
  const parsed = parseDocument(text);
  return { errors: parsed.errors.length, warnings: parsed.warnings.length };
}

export const yamlLintExtension = linter((view) => diagnoseYaml(view.state), {
  delay: 400,
});
