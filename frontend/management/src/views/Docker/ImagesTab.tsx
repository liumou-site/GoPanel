/** Docker 镜像标签页：列表筛选 + 上传导入 + 清理 + 删除 + 详情 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Input, Space, Table, message } from "antd";
import {
  CloudUploadOutlined,
  ClearOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import {
  getDockerImageDetail,
  getDockerImages,
  removeDockerImage,
} from "@/api/docker";
import type { DockerImageDetail } from "@/types/docker/detail";
import type { DockerImageItem } from "@/types/docker/response";
import { ImagesColumns } from "./ImagesColumns";
import ImageDetailDrawer from "./ImageDetailDrawer";
import CleanImagesModal from "./CleanImagesModal";
import UploadImageModal from "./UploadImageModal";
import "./docker.css";

export default function ImagesTab() {
  const [rows, setRows] = useState<DockerImageItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  const [importOpen, setImportOpen] = useState(false);
  const [cleanOpen, setCleanOpen] = useState(false);
  // 镜像详情抽屉（ISSUE #11）：点击标签按需 inspect 单个镜像
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DockerImageDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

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

  /** 打开镜像详情抽屉（失败时关闭并提示原因） */
  const showDetail = async (r: DockerImageItem) => {
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    try {
      // 优先用标签查询（可读性好），无标签时退回镜像 ID
      setDetail(await getDockerImageDetail(r.tags?.[0] || r.id));
    } catch (err) {
      message.error(reportError(err, "加载镜像详情失败"));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  const columns = ImagesColumns({ onView: showDetail, onRemove: removeImage });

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
      <ImageDetailDrawer
        open={detailOpen}
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetailOpen(false)}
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
