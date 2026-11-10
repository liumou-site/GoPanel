/**
 * 配置文件在线编辑抽屉：nginx / openresty / caddy 生效配置目录的文件
 * 列表、在线编辑保存（备份 + 语法校验，可强制）与服务重载入口。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Drawer,
  Input,
  Modal,
  Segmented,
  Space,
  Tooltip,
  message,
} from "antd";
import { FileAddOutlined, ThunderboltOutlined } from "@ant-design/icons";
import {
  listConfigSyncFiles,
  readConfigSyncFile,
  reloadConfigSyncService,
  saveConfigSyncFile,
} from "@/api/config_sync";
import type {
  ConfigFileInfoItem,
  SyncKind,
} from "@/types/manager/settings/config_files";
import { appModal } from "@/utils/themeModal";
import { reportError } from "@/utils/error";
import ConfigFileList from "./ConfigFileList";
import ConfigFileEditor from "./ConfigFileEditor";
import "./ConfigFileDrawer.css";

interface Props {
  open: boolean;
  onClose: () => void;
}

/** 服务类型选项与展示名（all = 全部已安装服务，默认） */
const kindOptions = [
  { value: "all", label: "全部" },
  { value: "nginx", label: "NGINX" },
  { value: "openresty", label: "OpenResty" },
  { value: "caddy", label: "Caddy" },
];

const kindLabels: Record<string, string> = {
  all: "全部",
  nginx: "NGINX",
  openresty: "OpenResty",
  caddy: "Caddy",
};

export default function ConfigFileDrawer({ open, onClose }: Props) {
  // 默认「全部」：聚合已安装服务目标（原生 + 容器形态）的站点配置
  const [kind, setKind] = useState<SyncKind>("all");
  const [files, setFiles] = useState<ConfigFileInfoItem[]>([]);
  const [listLoading, setListLoading] = useState(false);
  const [dirExists, setDirExists] = useState(true);
  const [activePath, setActivePath] = useState("");
  const [activeKind, setActiveKind] = useState<Exclude<SyncKind, ""> | "">("");
  const [activeTarget, setActiveTarget] = useState("");
  const [content, setContent] = useState("");
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [newName, setNewName] = useState("");

  const loadList = useCallback(async (k: SyncKind) => {
    setListLoading(true);
    try {
      const res = await listConfigSyncFiles(k);
      setFiles(res?.list ?? []);
      setDirExists(res?.exists ?? false);
    } catch (err) {
      message.error(reportError(err, "读取配置文件列表失败"));
      setFiles([]);
      setDirExists(false);
    } finally {
      setListLoading(false);
    }
  }, []);

  const openFile = useCallback(
    async (kind: SyncKind, path: string, target = "") => {
      const fileKind = (
        kind === "all" || kind === "" ? "nginx" : kind
      ) as Exclude<SyncKind, "">;
      try {
        const res = await readConfigSyncFile(fileKind, path, target);
        setActivePath(res.path);
        setActiveKind(fileKind);
        setActiveTarget(target);
        setContent(res.content);
        setDirty(false);
      } catch (err) {
        message.error(reportError(err, "读取配置文件失败"));
      }
    },
    [],
  );

  useEffect(() => {
    if (!open) return;
    loadList(kind);
  }, [open, kind, loadList]);

  const doSave = async (force: boolean) => {
    if (!activePath || !activeKind) return;
    setSaving(true);
    try {
      const res = await saveConfigSyncFile({
        kind: activeKind,
        path: activePath,
        content,
        force,
        target: activeTarget || undefined,
      });
      setDirty(false);
      message.success(
        res.backup ? `已保存，原文件备份至 ${res.backup}` : "已保存（新文件）",
      );
      loadList(kind);
      appModal().confirm({
        title: "重载服务使配置生效？",
        content: `将重载 ${kindLabels[activeKind]}`,
        okText: "重载",
        cancelText: "稍后",
        onOk: async () => {
          try {
            await reloadConfigSyncService(activeKind);
            message.success("服务已重载");
          } catch (err) {
            message.error(reportError(err, "重载失败"));
          }
        },
      });
    } catch (err) {
      message.error(reportError(err, "保存失败"), 8);
    } finally {
      setSaving(false);
    }
  };

  const doReload = async () => {
    if (!activeKind) return;
    setReloading(true);
    try {
      await reloadConfigSyncService(activeKind);
      message.success("服务已重载");
    } catch (err) {
      message.error(reportError(err, "重载失败"));
    } finally {
      setReloading(false);
    }
  };

  const createFile = async () => {
    const name = newName.trim();
    if (!name || name.includes("..")) {
      message.warning("请输入合法的文件名");
      return;
    }
    setCreateOpen(false);
    setNewName("");
    // 通过保存空内容在配置目录内创建新文件
    const path = `${files[0]?.dir ?? ""}/${name}`.replace(/\/+/g, "/");
    try {
      await saveConfigSyncFile({ kind, path, content: "# new config\n" });
      message.success("文件已创建");
      await loadList(kind);
      await openFile(kind, path);
    } catch (err) {
      message.error(reportError(err, "创建失败"));
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      width={960}
      title={
        <Space wrap>
          配置文件编辑
          <Segmented
            size="small"
            value={kind}
            onChange={(v) => setKind(v as Exclude<SyncKind, "">)}
            options={kindOptions}
          />
        </Space>
      }
      extra={
        <Space size={8}>
          {kind !== "all" && (
            <Button
              size="small"
              icon={<FileAddOutlined />}
              onClick={() => setCreateOpen(true)}
            >
              新建文件
            </Button>
          )}
          <Tooltip title="重载服务使配置生效（reload 失败自动回退 restart）">
            <Button
              size="small"
              icon={<ThunderboltOutlined />}
              loading={reloading}
              disabled={!activeKind}
              onClick={doReload}
            >
              重载服务
            </Button>
          </Tooltip>
        </Space>
      }
    >
      <div className="config-editor__layout">
        <ConfigFileList
          files={files}
          activePath={activePath}
          loading={listLoading}
          exists={dirExists}
          showKind={kind === "all"}
          onOpen={(item) => openFile(item.kind, item.path, item.target ?? "")}
        />
        <div className="config-editor__main">
          <ConfigFileEditor
            activePath={activePath}
            activeKind={activeKind}
            content={content}
            dirty={dirty}
            saving={saving}
            dirExists={dirExists}
            kindLabel={kindLabels[kind]}
            onContentChange={setContent}
            onSave={doSave}
            onDiscard={() => openFile(activeKind, activePath, activeTarget)}
          />
        </div>
      </div>
      <Modal
        open={createOpen}
        title={`在 ${kindLabels[kind]} 配置目录新建文件`}
        onCancel={() => setCreateOpen(false)}
        onOk={createFile}
        okText="创建"
      >
        <Input
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="例如 site.conf（OpenResty 可用 .conf / .lua）"
          onPressEnter={createFile}
        />
      </Modal>
    </Drawer>
  );
}
