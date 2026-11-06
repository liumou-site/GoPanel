/** 当前加速状态行（从 MirrorSourcesCard 抽出的纯展示组件） */
import { Button, Space, Tag } from "antd";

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
      <span style={{ color: "rgba(0,0,0,0.45)" }}>面板加速：</span>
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
      <span style={{ color: "rgba(0,0,0,0.45)" }}>系统加速：</span>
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
