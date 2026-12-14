/** 容器文件管理抽屉：目录浏览、上传与下载（Docker 兼容引擎 archive 接口） */
import { useEffect, useState } from "react";
import {
  Button,
  Drawer,
  Empty,
  Space,
  Table,
  Tag,
  Typography,
  Upload,
  message,
} from "antd";
import {
  DownloadOutlined,
  FolderOutlined,
  ReloadOutlined,
  UpOutlined,
  UploadOutlined,
} from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import {
  downloadContainerFile,
  getContainerFiles,
  uploadContainerFile,
} from "@/api/container";
import type { ContainerFileEntry } from "@/types/container/files";
import { formatBytes } from "@/utils/format";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  containerId: string;
  containerName: string;
  endpoint?: string;
  onClose: () => void;
}

function parentPath(path: string): string {
  if (!path || path === "/") return "/";
  const trimmed = path.replace(/\/+$/, "");
  const idx = trimmed.lastIndexOf("/");
  return idx <= 0 ? "/" : trimmed.slice(0, idx);
}

function dateText(seconds: number): string {
  if (!seconds) return "-";
  return new Date(seconds * 1000).toLocaleString("zh-CN", { hour12: false });
}

export default function ContainerFilesDrawer({
  open,
  containerId,
  containerName,
  endpoint,
  onClose,
}: Props) {
  const [path, setPath] = useState("/");
  const [entries, setEntries] = useState<ContainerFileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [uploading, setUploading] = useState(false);

  const load = async (target = path) => {
    if (!open || !containerId) return;
    setLoading(true);
    try {
      const result = await getContainerFiles(containerId, target, endpoint);
      setPath(result.path || target);
      setEntries(result.entries || []);
    } catch (err) {
      message.error(reportError(err, "读取容器目录失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (open) {
      setPath("/");
      void load("/");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, containerId, endpoint]);

  const upload = async (file: File) => {
    if (file.size > 256 * 1024 * 1024) {
      message.error("单文件不能超过 256MB");
      return;
    }
    setUploading(true);
    try {
      await uploadContainerFile({
        id: containerId,
        path,
        file,
        endpoint,
      });
      message.success(`已上传 ${file.name}`);
      await load();
    } catch (err) {
      message.error(reportError(err, "上传文件失败"));
    } finally {
      setUploading(false);
    }
  };

  const download = async (entry: ContainerFileEntry) => {
    try {
      const blob = await downloadContainerFile(
        containerId,
        entry.path,
        endpoint,
      );
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = entry.name;
      anchor.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      message.error(reportError(err, "下载文件失败"));
    }
  };

  const columns: ColumnsType<ContainerFileEntry> = [
    {
      title: "名称",
      dataIndex: "name",
      render: (name: string, entry) =>
        entry.is_dir ? (
          <Typography.Link onClick={() => void load(entry.path)}>
            <FolderOutlined /> {name}
          </Typography.Link>
        ) : (
          <Space size={6}>
            <span>{name}</span>
            {entry.link_target ? <Tag>链接 → {entry.link_target}</Tag> : null}
          </Space>
        ),
    },
    {
      title: "大小",
      dataIndex: "size",
      width: 100,
      render: (size: number, entry) => (entry.is_dir ? "-" : formatBytes(size)),
    },
    {
      title: "权限",
      dataIndex: "mode",
      width: 80,
    },
    {
      title: "修改时间",
      dataIndex: "mod_time",
      width: 170,
      render: (v: number) => dateText(v),
    },
    {
      title: "操作",
      key: "actions",
      width: 90,
      render: (_, entry) =>
        entry.is_dir ? null : (
          <Button
            size="small"
            icon={<DownloadOutlined />}
            onClick={() => void download(entry)}
          >
            下载
          </Button>
        ),
    },
  ];

  return (
    <Drawer
      title={`文件管理 · ${containerName}`}
      open={open}
      width={820}
      onClose={onClose}
      extra={
        <Space>
          <Typography.Text copyable style={{ fontSize: 12 }}>
            {path}
          </Typography.Text>
          <Upload
            showUploadList={false}
            beforeUpload={(file) => {
              void upload(file as File);
              return false;
            }}
          >
            <Button size="small" icon={<UploadOutlined />} loading={uploading}>
              上传
            </Button>
          </Upload>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => void load()}
          >
            刷新
          </Button>
        </Space>
      }
    >
      <Space style={{ marginBottom: 12 }}>
        <Button
          size="small"
          icon={<UpOutlined />}
          disabled={path === "/"}
          onClick={() => void load(parentPath(path))}
        >
          上级目录
        </Button>
        <Button
          size="small"
          onClick={() => void load("/")}
          disabled={path === "/"}
        >
          根目录
        </Button>
      </Space>
      {entries.length === 0 && !loading ? (
        <Empty description="目录为空，或当前引擎不支持文件管理" />
      ) : (
        <Table
          size="small"
          rowKey="path"
          loading={loading}
          dataSource={entries}
          columns={columns}
          pagination={false}
          scroll={{ y: 520 }}
        />
      )}
    </Drawer>
  );
}
