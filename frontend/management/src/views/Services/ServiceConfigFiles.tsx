/**
 * 主配置文件清单与站点配置目录
 *
 * - 表格展示主配置文件的宿主机映射路径与可读性，提供「查看」入口；
 * - 站点目录（conf.d / sites-enabled）列出片段文件，可逐个查看。
 */

import { useState } from "react";
import { Button, Space, Table, Tag } from "antd";
import { EyeOutlined, FolderOpenOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type {
  ServiceConfigDir,
  ServiceConfigFile,
} from "@/types/services/response";
import ServiceConfigViewer from "./ServiceConfigViewer";

interface ServiceConfigFilesProps {
  /** 服务标识（必填） */
  serviceName: string;
  /** 当前选中的容器 ID（多实例场景，读配置透传给后端） */
  container?: string;
  /** 主配置文件列表（必填） */
  files: ServiceConfigFile[];
  /** 站点配置目录列表（必填） */
  dirs: ServiceConfigDir[];
}

/** 可读性标签 */
function AvailableTag({ file }: { file: ServiceConfigFile }) {
  if (file.available) {
    return <Tag color="green">宿主机可读</Tag>;
  }
  return <Tag>{file.read_via}</Tag>;
}

/** 主配置文件列定义 */
function buildColumns(
  onView: (file: ServiceConfigFile) => void,
): ColumnsType<ServiceConfigFile> {
  return [
    {
      title: "配置文件",
      dataIndex: "path",
      render: (value: string) => <code>{value}</code>,
    },
    {
      title: "宿主机路径",
      dataIndex: "host_path",
      render: (value: string) =>
        value ? (
          <code>{value}</code>
        ) : (
          <span style={{ color: "var(--motrix-text-muted)" }}>
            未挂载（经 Docker API 读取）
          </span>
        ),
    },
    { title: "说明", dataIndex: "description" },
    {
      title: "状态",
      width: 120,
      render: (_, record) => <AvailableTag file={record} />,
    },
    {
      title: "操作",
      width: 90,
      render: (_, record) => (
        <Button
          size="small"
          icon={<EyeOutlined />}
          onClick={() => onView(record)}
        >
          查看
        </Button>
      ),
    },
  ];
}

/** 单个站点目录（含片段文件查看入口） */
function SiteDir({
  dir,
  onView,
}: {
  dir: ServiceConfigDir;
  onView: (file: ServiceConfigFile) => void;
}) {
  return (
    <div style={{ marginBottom: 12 }}>
      <Space wrap>
        <FolderOpenOutlined />
        <code>{dir.path}</code>
        {dir.host_path && (
          <span style={{ color: "var(--motrix-text-muted)" }}>
            → <code>{dir.host_path}</code>
          </span>
        )}
        <Tag>{(dir.files ?? []).length} 个站点文件</Tag>
      </Space>
      <Space size={4} wrap style={{ paddingLeft: 20, marginTop: 4 }}>
        {(dir.files ?? []).map((name) => (
          <Button
            key={name}
            size="small"
            type="link"
            onClick={() =>
              onView({
                path: `${dir.path}/${name}`,
                host_path: dir.host_path ? `${dir.host_path}/${name}` : ``,
                description: name,
                available: !!dir.host_path,
                read_via: `bind`,
              })
            }
          >
            {name}
          </Button>
        ))}
        {(dir.files ?? []).length === 0 && (
          <span style={{ color: "var(--motrix-text-muted)" }}>目录为空</span>
        )}
      </Space>
    </div>
  );
}

export default function ServiceConfigFiles({
  serviceName,
  container,
  files,
  dirs,
}: ServiceConfigFilesProps) {
  const [viewing, setViewing] = useState<ServiceConfigFile | null>(null);

  return (
    <>
      <Table<ServiceConfigFile>
        rowKey="path"
        size="small"
        pagination={false}
        columns={buildColumns(setViewing)}
        dataSource={files}
      />
      {(dirs ?? []).length > 0 && (
        <div style={{ marginTop: 12 }}>
          {(dirs ?? []).map((dir) => (
            <SiteDir key={dir.path} dir={dir} onView={setViewing} />
          ))}
        </div>
      )}
      <ServiceConfigViewer
        open={!!viewing}
        serviceName={serviceName}
        container={container}
        path={viewing?.path ?? ``}
        title={viewing?.description ?? viewing?.path ?? `配置文件`}
        onClose={() => setViewing(null)}
      />
    </>
  );
}
