/** 当前加速状态行（从 MirrorSourcesCard 抽出的纯展示组件） */
import { Button, Radio, Space, Tag, Tooltip, Typography } from "antd";

const { Text } = Typography;

export default function MirrorCurrentStatus({
  panelMirror,
  systemMirrors,
  showSystem = true,
  strategy,
  savingStrategy,
  onClearPanel,
  onClearSystem,
  onStrategyChange,
}: {
  /** 当前面板加速镜像站（主机[:端口]，空表示未启用） */
  panelMirror: string;
  /** 当前系统加速 daemon.json registry-mirrors（空表示未配置） */
  systemMirrors: string[];
  /** 是否展示系统加速（Kiri 模式隐藏） */
  showSystem?: boolean;
  /** 面板拉取策略：parallel（并行多站，默认）/ serial（串行兜底） */
  strategy: string;
  /** 策略保存中 */
  savingStrategy?: boolean;
  /** 清除面板加速（回调到卡片的 modal.confirm） */
  onClearPanel: () => void;
  /** 清除系统加速（回调到卡片的 modal.confirm） */
  onClearSystem: () => void;
  /** 切换拉取策略 */
  onStrategyChange: (strategy: string) => void;
}) {
  return (
    <Space orientation="vertical" size={6} style={{ width: "100%" }}>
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
        {showSystem ? (
          <>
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
          </>
        ) : null}
      </Space>
      <Space wrap>
        <Text type="secondary">拉取方式：</Text>
        <Tooltip title="并行多站：同时向多个镜像站拉取，先完成的胜出（实测最快、最稳）；串行兜底：按顺序逐个尝试，失败换下一个（并发更低、更省带宽）">
          <Radio.Group
            size="small"
            value={strategy || "parallel"}
            disabled={savingStrategy}
            onChange={(e) => onStrategyChange(e.target.value)}
          >
            <Radio.Button value="parallel">并行多站（推荐）</Radio.Button>
            <Radio.Button value="serial">串行兜底</Radio.Button>
          </Radio.Group>
        </Tooltip>
      </Space>
    </Space>
  );
}
