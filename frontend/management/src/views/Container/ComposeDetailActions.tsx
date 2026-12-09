/** 编排详情卡片的操作区：目录 / 文件管理 / 启动停止 / 重建 / 删除。 */
import { Button, Space } from "antd";
import {
  DeleteOutlined,
  FolderOpenOutlined,
  FolderOutlined,
} from "@ant-design/icons";
import type { DockerComposeItem } from "@/types/container/response";
import type { StoreInstalledItem } from "@/types/store/response";
import ComposeRecreate from "./ComposeRecreate";
import { composeProjectKey } from "./ComposeProjectList";

interface ComposeDetailActionsProps {
  current: DockerComposeItem;
  storeInstall?: StoreInstalledItem;
  acting: string;
  onDir: () => void;
  onJump: () => void;
  onAction: (action: string) => void;
  onFinished: () => void;
  onDelete: () => void;
}

export default function ComposeDetailActions({
  current,
  storeInstall,
  acting,
  onDir,
  onJump,
  onAction,
  onFinished,
  onDelete,
}: ComposeDetailActionsProps) {
  const key = composeProjectKey(current);
  return (
    <Space>
      <Button size="small" icon={<FolderOpenOutlined />} onClick={onDir}>
        目录
      </Button>
      <Button
        size="small"
        icon={<FolderOutlined />}
        title="在文件管理中打开该编排目录"
        onClick={onJump}
      >
        文件管理
      </Button>
      {current.status !== "running" && (
        <Button
          size="small"
          type="primary"
          loading={acting === key + "start"}
          onClick={() => onAction("start")}
        >
          启动
        </Button>
      )}
      {current.status === "running" && (
        <Button
          size="small"
          loading={acting === key + "stop"}
          onClick={() => onAction("stop")}
        >
          停止
        </Button>
      )}
      <ComposeRecreate
        key={key}
        project={current.name}
        endpoint={current.endpoint}
        onFinished={onFinished}
      />
      <Button
        size="small"
        danger
        icon={<DeleteOutlined />}
        title={
          storeInstall ? "该编排来自应用商店，将进入应用卸载流程" : undefined
        }
        onClick={onDelete}
      >
        删除
      </Button>
    </Space>
  );
}
