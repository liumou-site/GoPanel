/** 端口转发工具栏：节点筛选（综合视图）+ 刷新 + 新增 */
import { Button, Select, Space } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";

interface Props {
  /** 刷新列表 */
  onRefresh: () => void;
  /** 打开新增转发弹窗 */
  onCreate: () => void;
  /** 当前节点 socat 不可用时禁用新增（综合视图按所选节点在弹窗内校验） */
  createDisabled?: boolean;
  /** 是否综合视图（显示节点筛选项） */
  isAll?: boolean;
  /** 可选受管节点（综合视图的筛选数据源） */
  nodes?: { uuid: string; name: string }[];
  /** 当前节点筛选值（undefined = 全部节点，'' = 本机） */
  nodeFilter?: string;
  /** 节点筛选变更回调 */
  onNodeFilterChange?: (value?: string) => void;
}

export default function ForwardsToolbar({
  onRefresh,
  onCreate,
  createDisabled,
  isAll,
  nodes,
  nodeFilter,
  onNodeFilterChange,
}: Props) {
  return (
    <Space wrap className="fw-fwd-toolbar">
      {isAll && (
        <Select
          placeholder="全部节点"
          value={nodeFilter}
          onChange={onNodeFilterChange}
          style={{ width: 170, marginRight: "auto" }}
          allowClear
          options={[
            { value: "", label: "主节点" },
            ...(nodes || []).map((node) => ({
              value: node.uuid,
              label: node.name,
            })),
          ]}
        />
      )}
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
      <Button
        type="primary"
        icon={<PlusOutlined />}
        disabled={createDisabled}
        onClick={onCreate}
      >
        新增转发
      </Button>
    </Space>
  );
}
