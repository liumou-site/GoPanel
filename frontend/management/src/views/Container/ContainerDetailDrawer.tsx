/** 容器详情抽屉：状态 / 配置 / 端口 / 挂载 / 网络 / 环境变量 */
import { Button, Drawer, Space } from "antd";
import {
  CameraOutlined,
  FolderOpenOutlined,
  HeartOutlined,
} from "@ant-design/icons";
import { useState } from "react";
import type { DockerContainerDetail } from "@/types/container/detail";
import type { DockerContainerStat } from "@/types/container/response";
import ContainerDetailContent, {
  ContainerDetailTables,
} from "./ContainerDetailContent";
import ContainerFilesDrawer from "./ContainerFilesDrawer";
import LXCSnapshotModal from "./LXCSnapshotModal";
import ContainerHealModal from "./ContainerHealModal";

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: DockerContainerDetail | null; /** 容器详情数据（必填，null 表示未加载） */
  loading: boolean; /** 详情加载中状态（必填） */
  engine?: string; /** 当前引擎类型，用于展示引擎专属配置 */
  stat?: DockerContainerStat; /** 当前资源使用率（列表轮询数据） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
}

export default function ContainerDetailDrawer({
  open,
  detail,
  loading,
  engine,
  stat,
  onClose,
}: Props) {
  const lxc = engine === "lxc";
  const [filesOpen, setFilesOpen] = useState(false);
  const [snapshotOpen, setSnapshotOpen] = useState(false);
  const [healOpen, setHealOpen] = useState(false);
  return (
    <>
      <Drawer
        title={detail ? `容器详情 ${detail.name}` : "容器详情"}
        open={open}
        size={760}
        onClose={onClose}
        loading={loading}
        extra={
          detail ? (
            <Space>
              {!lxc ? (
                <Button
                  size="small"
                  icon={<FolderOpenOutlined />}
                  onClick={() => setFilesOpen(true)}
                >
                  文件
                </Button>
              ) : null}
              {!lxc ? (
                <Button
                  size="small"
                  icon={<HeartOutlined />}
                  onClick={() => setHealOpen(true)}
                >
                  自愈
                </Button>
              ) : (
                <Button
                  size="small"
                  icon={<CameraOutlined />}
                  onClick={() => setSnapshotOpen(true)}
                >
                  快照
                </Button>
              )}
            </Space>
          ) : undefined
        }
      >
        {detail && (
          <Space orientation="vertical" size={16} style={{ width: "100%" }}>
            <ContainerDetailContent detail={detail} lxc={lxc} stat={stat} />
            <ContainerDetailTables detail={detail} lxc={lxc} />
          </Space>
        )}
      </Drawer>
      {detail && !lxc ? (
        <ContainerHealModal
          open={healOpen}
          containerId={detail.id}
          containerName={detail.name}
          endpoint={detail.endpoint}
          onClose={() => setHealOpen(false)}
        />
      ) : null}
      {detail && !lxc ? (
        <ContainerFilesDrawer
          open={filesOpen}
          containerId={detail.id}
          containerName={detail.name}
          endpoint={detail.endpoint}
          onClose={() => setFilesOpen(false)}
        />
      ) : null}
      {detail && lxc ? (
        <LXCSnapshotModal
          open={snapshotOpen}
          container={detail.id}
          onClose={() => setSnapshotOpen(false)}
        />
      ) : null}
    </>
  );
}
