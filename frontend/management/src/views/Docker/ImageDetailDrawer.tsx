/** 镜像详情抽屉：标识 / 配置 / 暴露端口 / 声明的卷 / 环境变量 */
import { Descriptions, Drawer, Empty, Space, Table, Tag, Typography } from "antd";
import type { DockerImageDetail } from "@/types/docker/detail";
import { detailTime, formatBytes } from "./detailShared";

const { Text } = Typography;

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: DockerImageDetail | null; /** 镜像详情数据（必填，null 表示未加载） */
  loading: boolean; /** 详情加载中状态（必填） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
}

export default function ImageDetailDrawer({
  open,
  detail,
  loading,
  onClose,
}: Props) {
  const title = detail?.tags?.[0] || detail?.id?.slice(0, 19) || "";
  return (
    <Drawer
      title={title ? `镜像详情 ${title}` : "镜像详情"}
      open={open}
      width={720}
      onClose={onClose}
      loading={loading}
    >
      {detail && (
        <Space direction="vertical" size={16} style={{ width: "100%" }}>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="镜像 ID" span={2}>
              <Text copyable>{detail.id}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="大小">
              {formatBytes(detail.size_bytes)}
            </Descriptions.Item>
            <Descriptions.Item label="架构">
              {detail.architecture || "-"}
              {detail.variant ? ` / ${detail.variant}` : ""}
            </Descriptions.Item>
            <Descriptions.Item label="操作系统">
              {detail.os || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="系统版本">
              {detail.os_version || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="构建时间">
              {detailTime(detail.created)}
            </Descriptions.Item>
            <Descriptions.Item label="最近打标签">
              {detailTime(detail.last_tag_time)}
            </Descriptions.Item>
            <Descriptions.Item label="作者" span={2}>
              {detail.author || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="入口点" span={2}>
              <Text code>{detail.entrypoint || "-"}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="启动命令" span={2}>
              <Text code>{detail.cmd || "-"}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="工作目录">
              {detail.working_dir || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="默认用户">
              {detail.user || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="注释" span={2}>
              {detail.comment || "-"}
            </Descriptions.Item>
          </Descriptions>

          <StringList
            title="标签"
            items={detail.tags}
            empty="无标签"
            copyable
          />
          <StringList
            title="摘要"
            items={detail.digests}
            empty="无摘要"
            copyable
          />
          <StringList
            title="暴露端口"
            items={detail.exposed_ports}
            empty="无暴露端口"
            asTag
          />
          <StringList
            title="声明的卷"
            items={detail.volumes}
            empty="无卷声明"
          />

          <div>
            <h4>环境变量（{detail.env.length}）</h4>
            {detail.env.length === 0 ? (
              <Empty description="无环境变量" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              detail.env.map((item) => (
                <div key={item}>
                  <Text code>{item}</Text>
                </div>
              ))
            )}
          </div>

          <div>
            <h4>标签（{detail.labels.length}）</h4>
            {detail.labels.length === 0 ? (
              <Empty description="无标签" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              <Table
                rowKey="k"
                size="small"
                pagination={false}
                showHeader={false}
                columns={[{ dataIndex: "text" }]}
                dataSource={detail.labels.map((text) => ({ k: text, text }))}
              />
            )}
          </div>
        </Space>
      )}
    </Drawer>
  );
}

/** 字符串列表展示（空态友好；copyable 时提供复制；asTag 时用 Tag 呈现） */
function StringList(props: {
  title: string;
  items: string[];
  empty: string;
  copyable?: boolean;
  asTag?: boolean;
}) {
  const { title, items, empty, copyable, asTag } = props;
  return (
    <div>
      <h4>
        {title}（{items.length}）
      </h4>
      {items.length === 0 ? (
        <Empty description={empty} image={Empty.PRESENTED_IMAGE_SIMPLE} />
      ) : (
        items.map((item) =>
          asTag ? (
            <Tag key={item} style={{ marginBottom: 4 }}>
              {item}
            </Tag>
          ) : (
            <div key={item}>
              <Text code copyable={copyable}>
                {item}
              </Text>
            </div>
          ),
        )
      )}
    </div>
  );
}
