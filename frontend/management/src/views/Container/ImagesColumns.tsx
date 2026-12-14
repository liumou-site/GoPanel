/** Docker 镜像表格列定义（自 ImagesTab.tsx 拆分） */
import { Button, Popconfirm, Tag, Tooltip } from "antd";
import { SecurityScanOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerImageItem,
  DockerImageUpdateCheck,
} from "@/types/container/response";
import { formatDateTime } from "@/utils/format";
import { formatBytes } from "./detailShared";
import { ownerLabel } from "./containerColumnsShared";

/** 更新状态标签：未检测 / 摘要一致 / 摘要不一致 / 检测未完成
 *
 * 刻意不用「已是最新」「可更新」这类结论词：本地与远端摘要相同只能说明两边
 * 一致，检测失败也不等于「没有更新」。文案跟随事实，详细原文在悬浮里。 */
function UpdateStatusCell({ check }: { check?: DockerImageUpdateCheck }) {
  if (!check) {
    return (
      <Tooltip title="点击工具栏「检查更新」与远端仓库对比">
        <span style={{ color: "var(--text-3, #999)" }}>未检测</span>
      </Tooltip>
    );
  }
  if (check.reason) {
    return (
      <Tooltip title={check.reason}>
        <Tag color="default">检测未完成</Tag>
      </Tooltip>
    );
  }
  if (check.has_update) {
    return (
      <Tooltip
        title={`摘要不一致：本地 ${check.local_digest || "-"} → 远端 ${check.remote_digest || "-"}`}
      >
        <Tag color="orange">摘要不一致</Tag>
      </Tooltip>
    );
  }
  return (
    <Tooltip
      title={`本地与远端摘要相同：${check.local_digest || check.remote_digest || "-"}`}
    >
      <Tag color="green">摘要一致</Tag>
    </Tooltip>
  );
}

/** Docker 镜像表格列（点击标签查看镜像详情，ISSUE #11） */
export function ImagesColumns(opts: {
  onView: (r: DockerImageItem) => void;
  onRemove: (r: DockerImageItem) => void;
  onUpdate: (r: DockerImageItem) => void;
  onExport: (r: DockerImageItem) => void;
  onSync?: (r: DockerImageItem) => void;
  onScan?: (r: DockerImageItem) => void;
  canSync?: boolean;
  /** 更新检测结果（endpoint + 镜像 ID → 检测条目，未检测时缺省） */
  updates?: Record<string, DockerImageUpdateCheck>;
}): ColumnsType<DockerImageItem> {
  const {
    onView,
    onRemove,
    onUpdate,
    onExport,
    onSync,
    onScan,
    canSync,
    updates,
  } = opts;
  return [
    {
      title: "标签",
      dataIndex: "tags",
      key: "tags",
      render: (v: string[] | undefined, r) => {
        if (!v || v.length === 0) {
          return (
            <Button type="link" size="small" onClick={() => onView(r)}>
              {"<none>"}
            </Button>
          );
        }
        // 多标签逐个可点：任一标签都可以拉起同一个镜像的详情
        return (
          <span>
            {v.map((tag, i) => (
              <span key={tag}>
                {i > 0 && ", "}
                <Tooltip title="点击查看镜像详情">
                  <Button type="link" size="small" onClick={() => onView(r)}>
                    {tag}
                  </Button>
                </Tooltip>
              </span>
            ))}
          </span>
        );
      },
    },
    {
      title: "归属",
      key: "owner",
      width: 140,
      render: (_, r) => (
        <Tooltip title={r.endpoint || "默认引擎"}>
          <span>{ownerLabel(r.engine, r.owner)}</span>
        </Tooltip>
      ),
    },
    {
      title: "大小",
      dataIndex: "size_bytes",
      key: "size_bytes",
      render: (v: number) => formatBytes(v),
    },
    {
      title: "创建时间",
      dataIndex: "created",
      key: "created",
      render: (v: number) => formatDateTime(v * 1000),
    },
    {
      title: "更新",
      key: "update",
      width: 96,
      render: (_, r) => (
        <UpdateStatusCell check={updates?.[`${r.endpoint || ""}::${r.id}`]} />
      ),
    },
    {
      title: "操作",
      key: "actions",
      width: 380,
      render: (_, r) => (
        <>
          <Tooltip title="后台导出为 tar；完成后可在任务中心下载，默认保留 24 小时">
            <Button size="small" onClick={() => onExport(r)}>
              下载
            </Button>
          </Tooltip>
          <Tooltip
            title={
              r.tags?.length
                ? "拉取远程最新版本（后台任务，逐层进度实时展示）"
                : "无标签镜像无法从仓库拉取"
            }
          >
            <Button
              size="small"
              disabled={!r.tags?.length}
              onClick={() => onUpdate(r)}
              style={{ marginLeft: 8 }}
            >
              更新
            </Button>
          </Tooltip>
          {onSync && (
            <Tooltip
              title={
                !canSync
                  ? "需要存在多个 Docker 兼容引擎"
                  : r.tags?.length
                    ? "导出并加载到其它 Docker 兼容引擎（后台任务）"
                    : "无标签镜像不支持同步"
              }
            >
              <Button
                size="small"
                disabled={!canSync || !r.tags?.length}
                onClick={() => onSync(r)}
                style={{ marginLeft: 8 }}
              >
                同步
              </Button>
            </Tooltip>
          )}
          {onScan && (
            <Tooltip title="使用 Trivy 扫描镜像漏洞（后台任务）">
              <Button
                size="small"
                icon={<SecurityScanOutlined />}
                onClick={() => onScan(r)}
                style={{ marginLeft: 8 }}
              >
                扫描
              </Button>
            </Tooltip>
          )}
          <Popconfirm title="确认删除该镜像？" onConfirm={() => onRemove(r)}>
            <Button size="small" danger style={{ marginLeft: 8 }}>
              删除
            </Button>
          </Popconfirm>
        </>
      ),
    },
  ];
}
