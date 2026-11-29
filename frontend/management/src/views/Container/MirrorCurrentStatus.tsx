/** 当前加速状态与镜像池编辑行（从 MirrorSourcesCard 抽出） */
import { Button, Input, Radio, Space, Tag, Tooltip, Typography } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import { useState } from "react";

const { Text } = Typography;

export default function MirrorCurrentStatus({
  panelMirrors,
  panelMirrorAuto = false,
  maxPool = 3,
  savingPool = false,
  systemMirrors,
  showSystem = true,
  strategy,
  savingStrategy,
  onAddPanel,
  onResetPanel,
  onClearPanel,
  onRemovePanel,
  onClearSystem,
  onStrategyChange,
}: {
  /** 面板加速实际使用的镜像池（按拉取尝试顺序） */
  panelMirrors: string[];
  /** 镜像池是否全部来自自动挑选（在线且免登录），而非手动指定 */
  panelMirrorAuto?: boolean;
  /** 镜像池站点上限 */
  maxPool?: number;
  /** 镜像池保存中（禁用增删，避免连点） */
  savingPool?: boolean;
  /** 添加站点到镜像池；返回 true 表示已受理（成功后可清空输入框） */
  onAddPanel?: (mirror: string) => Promise<boolean>;
  /** 清空镜像池（回调到卡片的 modal.confirm） */
  onClearPanel?: () => void;
  /** 当前系统加速 daemon.json registry-mirrors（空表示未配置） */
  systemMirrors: string[];
  /** 是否展示系统加速（Kiri 模式隐藏） */
  showSystem?: boolean;
  /** 面板拉取策略：parallel（并行多站，默认）/ serial（串行兜底） */
  strategy: string;
  /** 策略保存中 */
  savingStrategy?: boolean;
  /** 恢复自动站点池（回调到卡片的 modal.confirm） */
  onResetPanel: () => void;
  /** 从镜像池移出单个站点（不传则标签不可关闭） */
  onRemovePanel?: (mirror: string) => void;
  /** 清除系统加速（回调到卡片的 modal.confirm） */
  onClearSystem: () => void;
  /** 切换拉取策略 */
  onStrategyChange: (strategy: string) => void;
}) {
  const mirrors = panelMirrors ?? [];
  const poolFull = mirrors.length >= maxPool;
  const [draft, setDraft] = useState("");
  const [adding, setAdding] = useState(false);

  const submitAdd = async () => {
    const value = draft.trim();
    if (!value || !onAddPanel || adding || savingPool || poolFull) return;
    setAdding(true);
    try {
      if (await onAddPanel(value)) {
        setDraft("");
      }
    } finally {
      setAdding(false);
    }
  };

  return (
    <Space orientation="vertical" size={6} style={{ width: "100%" }}>
      <Space wrap>
        {/* 标签用 antd 次级文字色：随明暗主题算法切换（此前硬编码 rgba(0,0,0,…) 在暗色下不可读） */}
        <Text type="secondary">
          面板加速（{mirrors.length}/{maxPool}）：
        </Text>
        {mirrors.length ? (
          <>
            {mirrors.map((mirror) => (
              <Tag
                key={mirror}
                color="green"
                closable={!!onRemovePanel && !savingPool}
                onClose={(event) => {
                  event.preventDefault();
                  onRemovePanel?.(mirror);
                }}
              >
                {mirror}
              </Tag>
            ))}
            {panelMirrorAuto ? (
              <Tooltip
                title={`自动镜像池（${mirrors.length} 个在线且免登录站点）：并行竞速 / 串行兜底都按此池工作，可在下方表格增删站点`}
              >
                <Tag color="cyan">自动镜像池</Tag>
              </Tooltip>
            ) : null}
          </>
        ) : (
          <Tag>
            {panelMirrorAuto
              ? "暂无可用站点（拉取直连）"
              : "镜像池为空（拉取直连）"}
          </Tag>
        )}
        {!panelMirrorAuto && (
          <Button
            size="small"
            type="link"
            disabled={savingPool}
            onClick={onResetPanel}
          >
            恢复自动站点池
          </Button>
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
      {onAddPanel && (
        <Space wrap>
          <Text type="secondary">镜像池操作：</Text>
          <Space.Compact size="small">
            <Input
              value={draft}
              allowClear
              disabled={savingPool || poolFull}
              placeholder={
                poolFull
                  ? `最多 ${maxPool} 个站点，请先移出`
                  : "添加站点，如 docker.1ms.run"
              }
              style={{ width: 240 }}
              onChange={(e) => setDraft(e.target.value)}
              onPressEnter={() => void submitAdd()}
            />
            <Button
              type="primary"
              ghost
              icon={<PlusOutlined />}
              loading={adding}
              disabled={savingPool || poolFull || !draft.trim()}
              onClick={() => void submitAdd()}
            >
              添加
            </Button>
          </Space.Compact>
          <Tooltip title="串行兜底按列表顺序逐个尝试；并行竞速同时使用全部站点">
            <Text type="secondary" style={{ fontSize: 12 }}>
              顺序即尝试顺序
            </Text>
          </Tooltip>
          {!panelMirrorAuto && mirrors.length > 0 && onClearPanel && (
            <Button
              size="small"
              type="link"
              danger
              disabled={savingPool}
              onClick={onClearPanel}
            >
              清空（直连）
            </Button>
          )}
        </Space>
      )}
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
