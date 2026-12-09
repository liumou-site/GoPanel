/**
 * 编排项目目录浏览抽屉：打开编排 compose 文件所在目录。
 *
 * - 顶部：上级目录 / 当前路径 / 刷新
 * - 列表：目录在前、文件在后；点目录进入，点文件只读查看内容
 * - 隐藏文件（.env 等）由后端跳过，.env 在环境变量 Tab 单独编辑
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Drawer, Empty, Modal, Table, Tag, message } from "antd";
import { ArrowUpOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  listDockerComposeDir,
  readDockerComposeFile,
} from "@/api/container_compose";
import type {
  DockerComposeDir,
  DockerComposeDirEntry,
} from "@/types/container/response";
import { reportError } from "@/utils/error";
import CopyButton from "@/components/CopyButton";

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  project: string; /** 编排项目名称（必填） */
  endpoint?: string; /** 项目所属引擎端点（多引擎聚合时必传） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
}

function fmtSize(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

export default function ComposeDirDrawer({
  open,
  project,
  endpoint,
  onClose,
}: Props) {
  const [dir, setDir] = useState<DockerComposeDir | null>(null);
  const [sub, setSub] = useState("");
  const [loading, setLoading] = useState(false);
  const [viewer, setViewer] = useState<{
    path: string;
    content: string;
  } | null>(null);

  const load = useCallback(
    async (target: string) => {
      if (!project) return;
      setLoading(true);
      try {
        const data = await listDockerComposeDir(project, target, endpoint);
        setDir(data ?? null);
      } catch (e) {
        reportError(e, "读取编排目录");
        setDir(null);
      } finally {
        setLoading(false);
      }
    },
    [project, endpoint],
  );

  useEffect(() => {
    if (open && project) {
      setSub("");
      setViewer(null);
      load("");
    }
  }, [open, project, load]);

  const enter = (entry: DockerComposeDirEntry) => {
    if (!entry.is_dir) {
      const path = sub ? `${sub}/${entry.name}` : entry.name;
      readDockerComposeFile(project, path, endpoint)
        .then((res) => setViewer({ path, content: res?.content ?? "" }))
        .catch((e) => message.error(reportError(e, "读取文件失败")));
      return;
    }
    const next = sub ? `${sub}/${entry.name}` : entry.name;
    setSub(next);
    load(next);
  };

  const goUp = () => {
    if (!sub) return;
    const idx = sub.lastIndexOf("/");
    const next = idx < 0 ? "" : sub.slice(0, idx);
    setSub(next);
    load(next);
  };

  const columns = [
    {
      title: "名称",
      dataIndex: "name",
      render: (name: string, row: DockerComposeDirEntry) => (
        <span
          style={{
            cursor: "pointer",
            color: row.is_dir ? "var(--accent)" : undefined,
          }}
        >
          {row.is_dir ? "📁 " : "📄 "}
          {name}
        </span>
      ),
    },
    {
      title: "权限",
      dataIndex: "mode",
      width: 130,
      render: (m: string) => <Tag>{m}</Tag>,
    },
    {
      title: "大小",
      dataIndex: "size",
      width: 100,
      render: (s: number) => fmtSize(s),
    },
    {
      title: "修改时间",
      dataIndex: "mod_time",
      width: 180,
      render: (t: string) => (t ? new Date(t).toLocaleString() : "-"),
    },
  ];

  return (
    <Drawer
      title={`编排目录：${project}（${dir?.dir || "."}）`}
      size={760}
      open={open}
      onClose={onClose}
      destroyOnHidden
      extra={
        <>
          <Button
            size="small"
            icon={<ArrowUpOutlined />}
            disabled={!sub}
            onClick={goUp}
            style={{ marginRight: 8 }}
          >
            上级
          </Button>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => load(sub)}
          />
        </>
      }
    >
      {!dir || dir.entries.length === 0 ? (
        <Empty description={loading ? "加载中..." : "目录为空"} />
      ) : (
        <Table
          size="small"
          rowKey="name"
          loading={loading}
          columns={columns}
          dataSource={dir.entries}
          pagination={false}
          onRow={(row) => ({
            onClick: () => enter(row),
            style: { cursor: "pointer" },
          })}
        />
      )}
      <Modal
        title={viewer?.path}
        open={!!viewer}
        onCancel={() => setViewer(null)}
        footer={
          <CopyButton
            size="small"
            label="文件内容"
            getText={() => viewer?.content || ""}
            disabled={!viewer?.content}
          />
        }
        width={720}
      >
        <pre
          style={{
            maxHeight: "60vh",
            overflow: "auto",
            fontSize: 12,
            whiteSpace: "pre-wrap",
          }}
        >
          {viewer?.content || "（空文件）"}
        </pre>
      </Modal>
    </Drawer>
  );
}
