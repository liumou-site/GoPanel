/** 当前加速状态行（从 MirrorSourcesCard 抽出的纯展示组件） */
import { Button, Space, Tag, Typography } from "antd";

const { Text } = Typography;

export default function MirrorCurrentStatus({
  panelMirror,
  systemMirrors,
  onClearPanel,
  onClearSystem,
}: {
  /** 当前面板加速镜像站（主机[:端口]，空表示未启用） */
  panelMirror: string;
  /** 当前系统加速 daemon.json registry-mirrors（空表示未配置） */
  systemMirrors: string[];
  /** 清除面板加速（回调到卡片的 modal.confirm） */
  onClearPanel: () => void;
  /** 清除系统加速（回调到卡片的 modal.confirm） */
  onClearSystem: () => void;
}) {
  return (
    <Space wrap>
      {/* 标签用 antd 次级文字色：随明暗主题算法切换（此前硬编码 rgba(0,0,0,…) 在暗色下不可读） */}
      <Text type="secondary">面板加速：</Text>
      {panelMirror ? (
        <>
          <Tag color="green">{panelMirror}</Tag>
          <Button size="small" type="link" onClick={onClearPanel}>
            清除
          </Button>
        </>
      ) : (
        <Tag>未启用（拉取直连）</Tag>
      )}
      <Text type="secondary">系统加速：</Text>
      {systemMirrors?.length ? (
        <>
          {systemMirrors.map((m) => (
            <Tag key={m} color="blue">
              {m}
            </Tag>
          ))}
          <Button size="small" type="link" onClick={onClearSystem}>
            清除
          </Button>
        </>
      ) : (
        <Tag>未配置（daemon.json 无 registry-mirrors）</Tag>
      )}
    </Space>
  );
}
