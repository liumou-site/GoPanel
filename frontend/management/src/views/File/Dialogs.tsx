/**
 * 文件管理弹窗编排：把页面级弹窗（新建/重命名/压缩/权限/复制移动/容量/内容）
 * 从 index.tsx 中拆出，让页面主体保持「工具栏 + 表格」的清晰结构。
 */
import PromptModal from "./components/PromptModal";
import CompressModal from "./components/CompressModal";
import ChmodModal from "./components/ChmodModal";
import TransferModal from "./components/TransferModal";
import UsageModal from "./components/UsageModal";
import FileContentModal from "./components/FileContentModal";
import type { TreeSelectNode } from "./tree";
import type { FileEntry } from "@/types/file";

/** 新建类弹窗形态 */
export type PromptMode = "mkdir" | "create" | "rename" | null;

export interface DialogsProps {
  promptMode: PromptMode; /** 新建/重命名弹窗形态（必填） */
  promptTitle: string; /** 弹窗标题（必填） */
  promptInitial: string; /** 输入框初始值（必填） */
  promptValidator?: (
    value: string,
  ) => string | null; /** 输入校验函数（可选） */
  onSubmitPrompt: (value: string) => void; /** 提交新建/重命名回调（必填） */
  onClosePrompt: () => void; /** 关闭弹窗回调（必填） */

  compressing: boolean; /** 压缩中状态（必填） */
  onSubmitCompress: (
    name: string,
    format: string,
  ) => void; /** 提交压缩回调（必填） */
  onCloseCompress: () => void; /** 关闭压缩弹窗回调（必填） */

  chmodOpen: boolean; /** 权限弹窗是否打开（必填） */
  onSubmitChmod: (
    mode: string,
    recursive: boolean,
  ) => void; /** 提交权限修改回调（必填） */
  onCloseChmod: () => void; /** 关闭权限弹窗回调（必填） */

  transfer:
    "copy" | "move" | null; /** 复制/移动操作类型（必填，null 表示关闭） */
  currentPath: string; /** 当前目录路径（必填） */
  dirOptions: TreeSelectNode[]; /** 目标目录树选项（必填） */
  onSubmitTransfer: (
    target: string,
    overwrite: boolean,
  ) => void; /** 提交复制/移动回调（必填） */
  onCloseTransfer: () => void; /** 关闭复制/移动弹窗回调（必填） */

  usagePath: string; /** 查看容量的路径（必填，空串表示关闭） */
  onCloseUsage: () => void; /** 关闭容量弹窗回调（必填） */

  viewing: FileEntry | null; /** 正在查看内容的文件条目（必填，null 表示关闭） */
  onCloseViewing: () => void; /** 关闭内容查看弹窗回调（必填） */
  onSavedContent: () => void; /** 内容保存成功回调（必填） */

  selectedEntries: FileEntry[]; /** 当前选中的文件条目列表（必填） */
}

export default function Dialogs(props: DialogsProps) {
  return (
    <>
      <PromptModal
        open={props.promptMode !== null}
        title={props.promptTitle}
        label={props.promptMode === "rename" ? "新名称" : "名称"}
        initialValue={props.promptInitial}
        placeholder={
          props.promptMode === "mkdir" ? "例如 logs" : "例如 app.conf"
        }
        validator={props.promptValidator}
        onSubmit={props.onSubmitPrompt}
        onClose={props.onClosePrompt}
      />
      <CompressModal
        open={props.compressing}
        entries={props.selectedEntries}
        onSubmit={props.onSubmitCompress}
        onClose={props.onCloseCompress}
      />
      <ChmodModal
        open={props.chmodOpen}
        entries={props.selectedEntries}
        onSubmit={props.onSubmitChmod}
        onClose={props.onCloseChmod}
      />
      <TransferModal
        open={props.transfer !== null}
        action={props.transfer ?? "copy"}
        entries={props.selectedEntries}
        currentPath={props.currentPath}
        options={props.dirOptions}
        onSubmit={props.onSubmitTransfer}
        onClose={props.onCloseTransfer}
      />
      <UsageModal
        open={!!props.usagePath}
        path={props.usagePath}
        onClose={props.onCloseUsage}
      />
      <FileContentModal
        entry={props.viewing}
        open={!!props.viewing}
        onClose={props.onCloseViewing}
        onSaved={props.onSavedContent}
      />
    </>
  );
}
