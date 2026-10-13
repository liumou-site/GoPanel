/** 配置文件列表（抽屉左侧）：主配置置顶，点击打开编辑 */
import { Empty, List, Space, Tag, Typography } from "antd";
import type { ConfigFileInfoItem } from "@/types/manager/settings/config_files";
import { formatBytes, formatDateTime } from "@/utils/format";

interface Props {
  files: ConfigFileInfoItem[]; /** 文件列表（必填） */
  activePath: string; /** 当前打开的文件路径（必填） */
  loading: boolean; /** 加载中（必填） */
  exists: boolean; /** 配置目录是否存在（必填） */
  showKind?: boolean; /** 聚合模式：显示文件所属服务（可选） */
  onOpen: (
    item: ConfigFileInfoItem,
  ) => void; /** 打开文件回调（必填，回传条目） */
}

export default function ConfigFileList({
  files,
  activePath,
  loading,
  showKind = false,
  onOpen,
}: Props) {
  return (
    <div className="config-editor__list">
      <List
        size="small"
        loading={loading}
        header={<Typography.Text type="secondary">配置文件</Typography.Text>}
        dataSource={files}
        locale={{
          emptyText: (
            <Empty
              description="配置目录为空或不存在"
              image={Empty.PRESENTED_IMAGE_SIMPLE}
            />
          ),
        }}
        renderItem={(item) => (
          <List.Item
            style={{
              cursor: "pointer",
              background:
                item.path === activePath ? "rgba(22,119,255,0.08)" : undefined,
              paddingInline: 8,
            }}
            onClick={() => onOpen(item)}
          >
            <Space size={4} wrap>
              {showKind && item.target_label && (
                <Tag color="purple">{item.target_label}</Tag>
              )}
              {item.is_main && <Tag color="blue">主配置</Tag>}
              <Typography.Text className="ssh-mono" style={{ fontSize: 12 }}>
                {item.name}
              </Typography.Text>
              <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                {formatBytes(item.size)} ·{" "}
                {formatDateTime(item.updated, "MM-DD HH:mm")}
              </Typography.Text>
            </Space>
          </List.Item>
        )}
      />
    </div>
  );
}
