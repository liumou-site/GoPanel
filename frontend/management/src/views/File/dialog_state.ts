/**
 * 弹窗状态与提交编排：把 index.tsx 的「7 个弹窗开关 + 提交回调」收口到本 hook。
 *
 * 目标：页面文件只保留「工具栏 + 表格」装配，弹窗细节不占用页面行数。
 */
import { useCallback, useState } from "react";
import { fileActions, type FileEntry } from "./actions-facade";
import type { PromptMode } from "./Dialogs";

/** useDialogs 依赖的页面上下文 */
export interface DialogContext {
  /** 当前目录相对路径 */
  currentPath: string;
  /** 已选条目（含名称与类型，用于重命名初值 / 覆盖确认） */
  selectedEntries: FileEntry[];
  /** 选中路径列表 */
  selected: string[];
  /** 操作成功后刷新目录并清空选择 */
  afterMutation: () => void;
}

export function useFileDialogs(ctx: DialogContext) {
  const [promptMode, setPromptMode] = useState<PromptMode>(null);
  const [compressing, setCompressing] = useState(false);
  const [chmodOpen, setChmodOpen] = useState(false);
  const [transfer, setTransfer] = useState<"copy" | "move" | null>(null);
  const [usagePath, setUsagePath] = useState("");
  const [viewing, setViewing] = useState<FileEntry | null>(null);

  const submitPrompt = useCallback(
    async (value: string) => {
      const target = ctx.currentPath ? `${ctx.currentPath}/${value}` : value;
      let ok = false;
      if (promptMode === "mkdir") ok = await fileActions.mkdir(target);
      if (promptMode === "create") ok = await fileActions.createFile(target);
      if (promptMode === "rename" && ctx.selected[0])
        ok = await fileActions.rename(ctx.selected[0], value);
      if (ok) {
        setPromptMode(null);
        ctx.afterMutation();
      }
    },
    [promptMode, ctx],
  );

  const submitCompress = useCallback(
    async (name: string, format: string) => {
      const ok = await fileActions.compress(
        ctx.selected,
        name,
        format,
        ctx.currentPath,
      );
      if (ok) {
        setCompressing(false);
        ctx.afterMutation();
      }
    },
    [ctx],
  );

  const submitChmod = useCallback(
    async (mode: string, recursive: boolean) => {
      const ok = await fileActions.chmod(ctx.selected, mode, recursive);
      if (ok) {
        setChmodOpen(false);
        ctx.afterMutation();
      }
    },
    [ctx],
  );

  const submitTransfer = useCallback(
    async (target: string, overwrite: boolean) => {
      const ok =
        transfer === "move"
          ? await fileActions.move(ctx.selected, target, overwrite)
          : await fileActions.copy(ctx.selected, target, overwrite);
      if (ok) {
        setTransfer(null);
        ctx.afterMutation();
      }
    },
    [transfer, ctx],
  );

  /** 重命名时的初值（单选才允许重命名） */
  const promptInitial =
    promptMode === "rename" ? (ctx.selectedEntries[0]?.name ?? "") : ``;

  return {
    promptMode,
    setPromptMode,
    promptInitial,
    submitPrompt,
    compressing,
    setCompressing,
    submitCompress,
    chmodOpen,
    setChmodOpen,
    submitChmod,
    transfer,
    setTransfer,
    submitTransfer,
    usagePath,
    setUsagePath,
    viewing,
    setViewing,
  };
}
