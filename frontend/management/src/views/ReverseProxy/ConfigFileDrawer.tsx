/**
 * 配置文件在线编辑抽屉：nginx / openresty / caddy 生效配置目录的文件
 * 列表、在线编辑保存（备份 + 语法校验，可强制）与服务重载入口。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Drawer,
  Empty,
  Input,
  Modal,
  Popconfirm,
  Segmented,
  Space,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import {
  FileAddOutlined,
  ReloadOutlined,
  SaveOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import {
  listConfigSyncFiles,
  readConfigSyncFile,
  reloadConfigSyncService,
  saveConfigSyncFile,
} from "@/api/config_sync";
import type {
  ConfigFileInfoItem,
  SyncKind,
} from "@/types/manager/settings/response";
import { reportError } from "@/utils/error";
import ConfigFileList from "./ConfigFileList";
import "./ConfigFileDrawer.css";

interface Props {
  open: boolean;
  onClose: () => void;
}

/** 服务类型选项与展示名 */
const kindOptions = [
  { value: "nginx", label: "NGINX" },
  { value: "openresty", label: "OpenResty" },
  { value: "caddy", label: "Caddy" },
];

const kindLabels: Record<string, string> = {
  nginx: "NGINX",
  openresty: "OpenResty",
  caddy: "Caddy",
};

export default function ConfigFileDrawer({ open, onClose }: Props) {
  const [kind, setKind] = useState<Exclude<SyncKind, "">>("nginx");
  const [files, setFiles] = useState<ConfigFileInfoItem[]>([]);
  const [listLoading, setListLoading] = useState(false);
  const [dirExists, setDirExists] = useState(true);
  const [activePath, setActivePath] = useState("");
  const [content, setContent] = useState("");
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [newName, setNewName] = useState("");

  const loadList = useCallback(async (k: Exclude<SyncKind, "">) => {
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
    async (path: string) => {
      try {
        const res = await readConfigSyncFile(kind, path);
        setActivePath(res.path);
        setContent(res.content);
        setDirty(false);
      } catch (err) {
        message.error(reportError(err, "读取配置文件失败"));
      }
    },
    [kind],
  );

  useEffect(() => {
    if (!open) return;
    loadList(kind);
  }, [open, kind, loadList]);

  const doSave = async (force: boolean) => {
    if (!activePath) return;
    setSaving(true);
    try {
      const res = await saveConfigSyncFile({
        kind,
        path: activePath,
        content,
        force,
      });
      setDirty(false);
      message.success(
        res.backup ? `已保存，原文件备份至 ${res.backup}` : "已保存（新文件）",
      );
      loadList(kind);
      Modal.confirm({
        title: "重载服务使配置生效？",
        content: `将执行 systemd reload 重载 ${kindLabels[kind]}`,
        okText: "重载",
        cancelText: "稍后",
        onOk: async () => {
          try {
            await reloadConfigSyncService(kind);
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
    setReloading(true);
    try {
      await reloadConfigSyncService(kind);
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
      openFile(path);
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
          <Button
            size="small"
            icon={<FileAddOutlined />}
            onClick={() => setCreateOpen(true)}
          >
            新建文件
          </Button>
          <Tooltip title="systemd reload（失败自动回退 restart）">
            <Button
              size="small"
              icon={<ThunderboltOutlined />}
              loading={reloading}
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
          onOpen={openFile}
        />
        <div className="config-editor__main">
          {activePath ? (
            <>
              <Space style={{ marginBottom: 8 }} wrap>
                <Typography.Text className="ssh-mono" copyable>
                  {activePath}
                </Typography.Text>
                {dirty && <Tag color="orange">未保存</Tag>}
              </Space>
              <Input.TextArea
                value={content}
                onChange={(e) => {
                  setContent(e.target.value);
                  setDirty(true);
                }}
                rows={26}
                className="ssh-mono config-editor__textarea"
                spellCheck={false}
              />
              <Space style={{ marginTop: 12 }} wrap>
                <Button
                  type="primary"
                  icon={<SaveOutlined />}
                  loading={saving}
                  disabled={!dirty}
                  onClick={() => doSave(false)}
                >
                  保存（校验 + 备份）
                </Button>
                <Popconfirm
                  title="跳过语法校验强制保存？"
                  description="仅建议在校验命令不可用且确认内容正确时使用"
                  onConfirm={() => doSave(true)}
                >
                  <Button danger disabled={!dirty} loading={saving}>
                    强制保存
                  </Button>
                </Popconfirm>
                <Button
                  icon={<ReloadOutlined />}
                  onClick={() => openFile(activePath)}
                >
                  放弃修改
                </Button>
              </Space>
            </>
          ) : (
            <>
              {!dirExists && (
                <Alert
                  type="info"
                  showIcon
                  message={`未检测到 ${kindLabels[kind]} 的配置目录`}
                  description="可在「系统设置」中自定义该服务的配置目录，或确认服务已安装。"
                />
              )}
              <Empty description="从左侧选择要编辑的配置文件" />
            </>
          )}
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
