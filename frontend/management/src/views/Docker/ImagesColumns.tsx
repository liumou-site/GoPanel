/** Docker 镜像表格列定义（自 ImagesTab.tsx 拆分） */
import { Button, Popconfirm, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { DockerImageItem } from "@/types/docker/response";
import { formatDateTime } from "@/utils/format";
import { formatBytes } from "./detailShared";

/** Docker 镜像表格列（点击标签查看镜像详情，ISSUE #11） */
export function ImagesColumns(opts: {
  onView: (r: DockerImageItem) => void;
  onRemove: (id: string) => void;
}): ColumnsType<DockerImageItem> {
  const { onView, onRemove } = opts;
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
      title: "操作",
      key: "actions",
      render: (_, r) => (
        <Popconfirm title="确认删除该镜像？" onConfirm={() => onRemove(r.id)}>
          <Button size="small" danger>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];
}
