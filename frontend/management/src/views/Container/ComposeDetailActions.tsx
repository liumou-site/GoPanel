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

interface ComposeDetailActionsProps {
  current: DockerComposeItem;
  storeInstall?: StoreInstalledItem;
  acting: string;
  onDir: () => void;
  onJump: () => void;
  onAction: (project: string, action: string) => void;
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
          loading={acting === current.name + "start"}
          onClick={() => onAction(current.name, "start")}
        >
          启动
        </Button>
      )}
      {current.status === "running" && (
        <Button
          size="small"
          loading={acting === current.name + "stop"}
          onClick={() => onAction(current.name, "stop")}
        >
          停止
        </Button>
      )}
      <ComposeRecreate
        key={current.name}
        project={current.name}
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
