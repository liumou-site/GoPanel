/**
 * 文件管理页（参考 1Panel 的文件管理）
 *
 * 分层结构：
 *  - api/file.ts               接口调用
 *  - hooks/useFileManager.ts   目录浏览与选择集状态
 *  - views/File/actions.ts     操作语义与提示文案（批量结果汇总）
 *  - views/File/dialog_state.ts 弹窗状态与提交编排
 *  - views/File/components/*   纯展示组件（表格 / 工具栏 / 各弹窗）
 *  - 本文件：状态装配 + 工具栏/表格装配
 *
 * 支持从 Docker 编排管理页跳转定位：URL 形如 /manager/file?path=<相对路径>。
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Button, Card, Space } from "antd";
import { appModal } from "@/utils/themeModal";
import type { UploadProps } from "antd";
import PageTitle from "@/components/PageTitle";
import { useFileManager } from "@/hooks/useFileManager";
import { fileActions } from "./actions";
import Dialogs from "./Dialogs";
import { useFileDialogs } from "./dialog_state";
import FileTable from "./components/FileTable";
import FileToolbar from "./components/FileToolbar";
import BoundaryAlert from "./components/BoundaryAlert";
import PathBar from "./components/PathBar";
import { buildDirOptions } from "./tree";
import type { FileEntry } from "@/types/file";
import "./file.css";

const PROMPT_TITLES = {
  mkdir: "新建目录",
  create: "新建文件",
  rename: "重命名",
};

export default function ManagerFile() {
  const [searchParams] = useSearchParams();
  const initialPath = searchParams.get("path") ?? "";
  const fm = useFileManager(initialPath);

  // URL 带 path 时（编排页跳转）定位到该目录
  useEffect(() => {
    if (initialPath) fm.jump(initialPath);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialPath]);

  const afterMutation = useCallback(() => {
    fm.reload();
    fm.setSelected([]);
  }, [fm]);

  const dialogs = useFileDialogs({
    currentPath: fm.nav.path,
    selectedEntries: fm.selectedEntries,
    selected: fm.selected,
    afterMutation,
  });

  const dirOptions = useMemo(
    () =>
      buildDirOptions(
        fm.nav.path,
        (fm.dir?.entries ?? [])
          .filter((e) => e.kind === "dir")
          .map((e) => e.name),
      ),
    [fm.nav.path, fm.dir],
  );

  const onOpenEntry = useCallback(
    (entry: FileEntry) => {
      if (entry.kind === "dir") fm.enter(entry);
      else dialogs.setViewing(entry);
    },
    [fm, dialogs],
  );

  const onUpload: UploadProps["customRequest"] = useCallback(
    async (options) => {
      const raw = options.file as File;
      if (await fileActions.upload(raw, fm.nav.path, false)) {
        options.onSuccess?.({});
        afterMutation();
        return;
      }
      appModal().confirm({
        title: `${raw.name} 上传未完成`,
        content: "若因同名文件导致，是否覆盖后重试？",
        okText: "覆盖重试",
        cancelText: "取消",
        onOk: async () => {
          if (await fileActions.upload(raw, fm.nav.path, true)) afterMutation();
        },
      });
    },
    [fm.nav.path, afterMutation],
  );

  // 拖拽上传：文件拖入列表区域时批量上传到当前目录
  const [dropActive, setDropActive] = useState(false);
  const dropDepth = useRef(0);
  const onDropUpload = useCallback(
    async (event: React.DragEvent<HTMLDivElement>) => {
      event.preventDefault();
      dropDepth.current = 0;
      setDropActive(false);
      const files = Array.from(event.dataTransfer.files || []);
      if (files.length === 0) return;
      const failed: string[] = [];
      for (const raw of files) {
        if (!(await fileActions.upload(raw, fm.nav.path, false))) {
          failed.push(raw.name);
        }
      }
      if (failed.length > 0) {
        appModal().confirm({
          title: "部分文件上传未完成",
          content: `${failed.join("、")} 因同名文件等原因失败，是否覆盖后重试？`,
          okText: "覆盖重试",
          cancelText: "取消",
          onOk: async () => {
            for (const name of failed) {
              const raw = files.find((f) => f.name === name);
              if (raw && (await fileActions.upload(raw, fm.nav.path, true))) {
                afterMutation();
              }
            }
          },
        });
      }
      afterMutation();
    },
    [fm.nav.path, afterMutation],
  );

  const onDelete = () => {
    appModal().confirm({
      title: "确认删除",
      content: `将删除 ${fm.selected.length} 项（目录递归删除，不可恢复）`,
      okText: "删除",
      okButtonProps: { danger: true },
      onOk: async () => {
        if (await fileActions.remove(fm.selected)) afterMutation();
      },
    });
  };

  return (
    <div>
      <PageTitle title="文件管理" />
      <BoundaryAlert />
      <Card
        size="small"
        title={
          <PathBar
            root={fm.root?.root ?? ""}
            roots={fm.dir?.roots ?? fm.root?.roots ?? []}
            path={fm.nav.path}
            readonly={fm.root?.readonly ?? false}
            onJump={fm.jump}
          />
        }
        extra={
          <Space>
            <Button
              size="small"
              disabled={fm.selected.length !== 1}
              onClick={() => dialogs.setUsagePath(fm.selected[0] ?? "")}
            >
              计算大小
            </Button>
            <Button
              size="small"
              disabled={fm.selected.length === 0}
              onClick={() => dialogs.setChmodOpen(true)}
            >
              修改权限
            </Button>
          </Space>
        }
      >
        <div
          onDragEnter={(e) => {
            e.preventDefault();
            dropDepth.current += 1;
            setDropActive(true);
          }}
          onDragOver={(e) => e.preventDefault()}
          onDragLeave={() => {
            dropDepth.current = Math.max(0, dropDepth.current - 1);
            if (dropDepth.current === 0) setDropActive(false);
          }}
          onDrop={onDropUpload}
          style={{
            position: "relative",
            outline: dropActive ? "2px dashed #1677ff" : undefined,
            outlineOffset: "-4px",
            borderRadius: 6,
          }}
        >
          <FileToolbar
            dirName={fm.dir?.name ?? "/"}
            parentPath={fm.dir?.parent ?? ""}
            selected={fm.selectedEntries}
            showHidden={fm.nav.showHidden}
            loading={fm.loading}
            onToggleHidden={(value) => fm.refresh({ showHidden: value })}
            onGoParent={() => fm.jump(fm.dir?.parent ?? "")}
            onRefresh={() => fm.reload()}
            onSearch={(keyword) => fm.refresh({ keyword })}
            onMkdir={() => dialogs.setPromptMode("mkdir")}
            onCreateFile={() => dialogs.setPromptMode("create")}
            onRename={() => dialogs.setPromptMode("rename")}
            onCompress={() => dialogs.setCompressing(true)}
            onExtract={() => {
              const target = fm.selectedEntries[0];
              if (target)
                fileActions
                  .extract(target.path)
                  .then((ok) => ok && afterMutation());
            }}
            onCopy={() => dialogs.setTransfer("copy")}
            onMove={() => dialogs.setTransfer("move")}
            onDownload={() => fileActions.download(fm.selectedEntries)}
            onDelete={onDelete}
            onUpload={onUpload}
          />
          {fm.dir?.truncated && (
            <div className="fm-toolbar-path" style={{ marginBottom: 8 }}>
              目录条目过多，仅展示前 {fm.dir.entries.length}{" "}
              项，请用搜索缩小范围
            </div>
          )}
          <FileTable
            entries={fm.dir?.entries ?? []}
            loading={fm.loading}
            selected={fm.selected}
            onSelect={fm.setSelected}
            onEnterDir={(entry) => fm.enter(entry)}
            onOpen={onOpenEntry}
          />
        </div>
      </Card>

      <Dialogs
        promptMode={dialogs.promptMode}
        promptTitle={PROMPT_TITLES[dialogs.promptMode ?? "mkdir"]}
        promptInitial={dialogs.promptInitial}
        promptValidator={
          dialogs.promptMode === "rename"
            ? undefined
            : (value) => {
                if (!value) return "不能为空";
                if (/[\\/]/.test(value)) return "名称中不能包含路径分隔符";
                if (fm.dir?.entries.some((e) => e.name === value))
                  return "当前目录下已存在同名项";
                return null;
              }
        }
        onSubmitPrompt={dialogs.submitPrompt}
        onClosePrompt={() => dialogs.setPromptMode(null)}
        compressing={dialogs.compressing}
        onSubmitCompress={dialogs.submitCompress}
        onCloseCompress={() => dialogs.setCompressing(false)}
        chmodOpen={dialogs.chmodOpen}
        onSubmitChmod={dialogs.submitChmod}
        onCloseChmod={() => dialogs.setChmodOpen(false)}
        transfer={dialogs.transfer}
        currentPath={fm.nav.path}
        dirOptions={dirOptions}
        onSubmitTransfer={dialogs.submitTransfer}
        onCloseTransfer={() => dialogs.setTransfer(null)}
        usagePath={dialogs.usagePath}
        onCloseUsage={() => dialogs.setUsagePath("")}
        viewing={dialogs.viewing}
        onCloseViewing={() => dialogs.setViewing(null)}
        onSavedContent={afterMutation}
        selectedEntries={fm.selectedEntries}
      />
    </div>
  );
}
