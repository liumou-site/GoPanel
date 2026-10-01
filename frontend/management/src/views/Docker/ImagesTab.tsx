/** Docker 镜像标签页：列表筛选 + 上传导入 + 清理 + 删除 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Input, Popconfirm, Space, Table, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  CloudUploadOutlined,
  ClearOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { getDockerImages, removeDockerImage } from "@/api/docker";
import type { DockerImageItem } from "@/types/docker/response";
import { formatDateTime } from "@/utils/format";
import CleanImagesModal from "./CleanImagesModal";
import UploadImageModal from "./UploadImageModal";
import "./docker.css";

export default function ImagesTab() {
  const [rows, setRows] = useState<DockerImageItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  const [importOpen, setImportOpen] = useState(false);
  const [cleanOpen, setCleanOpen] = useState(false);

  const load = useCallback(
    async (n = name) => {
      setLoading(true);
      try {
        setRows(await getDockerImages({ name: n }));
      } catch (err) {
        message.error(reportError(err, "加载镜像失败"));
      } finally {
        setLoading(false);
      }
    },
    [name],
  );

  useEffect(() => {
    load("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const removeImage = async (id: string) => {
    try {
      await removeDockerImage(id);
      message.success("删除成功");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns: ColumnsType<DockerImageItem> = [
    {
      title: "标签",
      dataIndex: "tags",
      key: "tags",
      render: (v?: string[]) => (v && v.length > 0 ? v.join(", ") : "-"),
      ellipsis: true,
    },
    {
      title: "大小",
      dataIndex: "size_bytes",
      key: "size_bytes",
      render: (v: number) => `${(v / 1024 / 1024).toFixed(1)} MB`,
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
        <Popconfirm
          title="确认删除该镜像？"
          onConfirm={() => removeImage(r.id)}
        >
          <Button size="small" danger>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      <Space className="docker-filter-bar">
        <Input
          prefix={<SearchOutlined />}
          placeholder="按镜像名称筛选"
          value={name}
          onChange={(e) => setName(e.target.value)}
          onPressEnter={() => load()}
          style={{ width: 240 }}
        />
        <Button onClick={() => load()}>查询</Button>
        <Button
          type="primary"
          icon={<CloudUploadOutlined />}
          onClick={() => setImportOpen(true)}
        >
          上传镜像
        </Button>
        <Button
          danger
          icon={<ClearOutlined />}
          onClick={() => setCleanOpen(true)}
        >
          清理镜像
        </Button>
        <Button icon={<ReloadOutlined />} onClick={() => load()}>
          刷新
        </Button>
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
      />
      <UploadImageModal
        open={importOpen}
        onCancel={() => setImportOpen(false)}
        onDone={() => {
          setImportOpen(false);
          load();
        }}
      />
      <CleanImagesModal
        open={cleanOpen}
        onCancel={() => setCleanOpen(false)}
        onDone={() => load()}
      />
    </div>
  );
}
