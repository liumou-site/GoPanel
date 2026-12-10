/**
 * YAML 编辑器：CodeMirror 6 + YAML 语法高亮 / 行号 / 折叠 / 括号匹配 /
 * 行内语法诊断 + Ctrl（macOS 为 Cmd）+ S 保存。
 *
 * 用于容器编排文件与应用商店安装向导的 compose.yaml 编辑，
 * 不替换 .env 等非 YAML 文本输入。
 */
import { useEffect, useMemo, useRef, useState } from "react";
import { Compartment, EditorState, Prec } from "@codemirror/state";
import {
  EditorView,
  keymap,
  placeholder as editorPlaceholder,
} from "@codemirror/view";
import { basicSetup } from "codemirror";
import { yaml } from "@codemirror/lang-yaml";
import { lintGutter } from "@codemirror/lint";
import { syntaxHighlighting } from "@codemirror/language";
import {
  readOnlyExtensions,
  summarizeYaml,
  yamlEditorTheme,
  yamlHighlightStyle,
  yamlLintExtension,
} from "./yamlEditorSupport";
import "./yaml-editor.css";

interface Props {
  value: string;
  onChange: (value: string) => void;
  readOnly?: boolean;
  minHeight?: number;
  maxHeight?: number;
  placeholder?: string;
  ariaLabel?: string;
  /** 编辑器内 Ctrl/⌘ + S 的回调；不传则不注册快捷键 */
  onSave?: () => void;
  className?: string;
}

interface CursorPosition {
  line: number;
  column: number;
}

export default function YamlEditor({
  value,
  onChange,
  readOnly = false,
  minHeight = 340,
  maxHeight = 680,
  placeholder = "# 在此编辑 YAML…",
  ariaLabel = "YAML 编辑器",
  onSave,
  className,
}: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const onChangeRef = useRef(onChange);
  const onSaveRef = useRef(onSave);
  const valueRef = useRef(value);
  const applyingExternal = useRef(false);
  const readOnlyCompartment = useRef(new Compartment()).current;
  const [cursor, setCursor] = useState<CursorPosition>({ line: 1, column: 1 });

  onChangeRef.current = onChange;
  onSaveRef.current = onSave;
  valueRef.current = value;

  const validation = useMemo(() => summarizeYaml(value), [value]);

  useEffect(() => {
    const parent = hostRef.current;
    if (!parent) return;

    const view = new EditorView({
      state: EditorState.create({
        doc: valueRef.current,
        extensions: [
          basicSetup,
          yaml(),
          yamlLintExtension,
          lintGutter(),
          Prec.high(syntaxHighlighting(yamlHighlightStyle)),
          yamlEditorTheme,
          EditorState.tabSize.of(2),
          EditorView.lineWrapping,
          EditorView.contentAttributes.of({
            "aria-label": ariaLabel,
            spellcheck: "false",
          }),
          editorPlaceholder(placeholder),
          readOnlyCompartment.of(readOnlyExtensions(readOnly)),
          Prec.highest(
            keymap.of([
              {
                key: "Mod-s",
                preventDefault: true,
                run: () => {
                  const save = onSaveRef.current;
                  if (!save) return false;
                  save();
                  return true;
                },
              },
            ]),
          ),
          EditorView.updateListener.of((update) => {
            if (update.docChanged && !applyingExternal.current) {
              onChangeRef.current(update.state.doc.toString());
            }
            if (update.docChanged || update.selectionSet) {
              const head = update.state.selection.main.head;
              const line = update.state.doc.lineAt(head);
              setCursor({
                line: line.number,
                column: head - line.from + 1,
              });
            }
          }),
          EditorView.theme({
            ".cm-scroller": {
              minHeight: `${minHeight}px`,
              maxHeight: `${maxHeight}px`,
              overflow: "auto",
              lineHeight: "1.65",
            },
          }),
        ],
      }),
      parent,
    });
    viewRef.current = view;
    return () => {
      view.destroy();
      viewRef.current = null;
    };
  }, [ariaLabel, maxHeight, minHeight, placeholder, readOnlyCompartment]);

  /** 外部内容变化（加载 / 保存 / 恢复生成内容）时整体替换文档 */
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    const current = view.state.doc.toString();
    if (current === value) return;
    applyingExternal.current = true;
    view.dispatch({
      changes: { from: 0, to: current.length, insert: value },
    });
    applyingExternal.current = false;
  }, [value]);

  /** 安装向导预览/编辑切换时热更新只读状态 */
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      effects: readOnlyCompartment.reconfigure(readOnlyExtensions(readOnly)),
    });
  }, [readOnly, readOnlyCompartment]);

  const issueText =
    validation.errors > 0
      ? `${validation.errors} 个语法错误`
      : validation.warnings > 0
        ? `${validation.warnings} 个警告`
        : "语法正常";

  return (
    <div
      className={["yaml-editor", className].filter(Boolean).join(" ")}
      data-readonly={readOnly ? "true" : "false"}
    >
      <div ref={hostRef} className="yaml-editor-host" />
      <div className="yaml-editor-status" aria-live="polite">
        <span className="yaml-editor-badge">YAML</span>
        <span>
          第 {cursor.line} 行，第 {cursor.column} 列
        </span>
        <span
          className={
            validation.errors > 0
              ? "yaml-editor-status-error"
              : validation.warnings > 0
                ? "yaml-editor-status-warning"
                : "yaml-editor-status-ok"
          }
        >
          {issueText}
        </span>
        <span className="yaml-editor-status-spacer" />
        {onSave ? <span>Ctrl/⌘ + S 保存</span> : null}
      </div>
    </div>
  );
}
