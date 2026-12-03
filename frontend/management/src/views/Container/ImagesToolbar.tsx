/** 镜像列表筛选栏：名称 / 悬空 / 引擎归属筛选 + 拉取、导入、更新检测、清理 */
import { Button, Input, Select, Space } from "antd";
import {
  CloudDownloadOutlined,
  CloudUploadOutlined,
  ClearOutlined,
  ReloadOutlined,
  SearchOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import { useEngineFilterOptions } from "./engineFilterOptions";

export default function ImagesToolbar(props: {
  name: string;
  onNameChange: (v: string) => void;
  dangling: string;
  onDanglingChange: (v: string) => void;
  engine: string;
  onEngineChange: (v: string) => void;
  onSearch: () => void;
  onPull: () => void;
  onImport: () => void;
  onCheck: () => void;
  checking: boolean;
  onClean: () => void;
  onRefresh: () => void;
  /** LXC 模式下隐藏 Docker 专属筛选与操作，仅保留引擎切换 */
  lxcMode?: boolean;
}) {
  const engineOptions = useEngineFilterOptions();
  if (props.lxcMode) {
    return (
      <Space className="docker-filter-bar" wrap>
        <Select
          value={props.engine}
          style={{ width: 140 }}
          onChange={props.onEngineChange}
          options={engineOptions}
        />
        <span className="text-secondary">
          LXC 镜像使用独立管理入口，Docker 拉取 / 上传 / 清理操作已隐藏
        </span>
      </Space>
    );
  }
  return (
    <Space className="docker-filter-bar" wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按镜像名称筛选"
        value={props.name}
        onChange={(e) => props.onNameChange(e.target.value)}
        onPressEnter={props.onSearch}
        style={{ width: 220 }}
      />
      <Select
        value={props.engine}
        style={{ width: 140 }}
        onChange={props.onEngineChange}
        options={engineOptions}
      />
      <Select
        value={props.dangling}
        style={{ width: 130 }}
        onChange={props.onDanglingChange}
        options={[
          { value: "", label: "全部镜像" },
          { value: "true", label: "悬空镜像" },
          { value: "false", label: "已打标签" },
        ]}
      />
      <Button onClick={props.onSearch}>查询</Button>
      <Button
        type="primary"
        icon={<CloudDownloadOutlined />}
        onClick={props.onPull}
      >
        拉取
      </Button>
      <Button icon={<CloudUploadOutlined />} onClick={props.onImport}>
        上传镜像
      </Button>
      <Button
        icon={<SyncOutlined />}
        loading={props.checking}
        onClick={props.onCheck}
      >
        检查更新
      </Button>
      <Button danger icon={<ClearOutlined />} onClick={props.onClean}>
        清理镜像
      </Button>
      <Button icon={<ReloadOutlined />} onClick={props.onRefresh}>
        刷新
      </Button>
    </Space>
  );
}
