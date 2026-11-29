/**
 * 镜像加速源卡片：自动获取可用加速源（status.anye.xyz），并维护面板加速镜像池。
 *
 * 两种落点，各自生效口径不同，界面上分开说清楚：
 *  - 面板加速：维护面板镜像池（可增删站点），面板发起的拉取按池并行竞速 /
 *    串行兜底，立即生效、不动引擎；
 *  - 系统加速：写入 daemon.json 的 registry-mirrors 并安全重启 Docker（需逐字
 *    输入「确认重启」，重启会短暂停掉容器）。确认与结果弹窗见 SystemMirrorModal。
 */
import { Button, Card, Space, Table, Tooltip, Typography } from "antd";
import {
  LinkOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import type { DockerMirrorSource } from "@/types/container/response";
import MirrorRawResponse from "./MirrorRawResponse";
import MirrorCurrentStatus from "./MirrorCurrentStatus";
import SystemMirrorModal from "./SystemMirrorModal";
import buildMirrorColumns, {
  MAX_MIRROR_POOL,
  usableMirrorSource,
} from "./MirrorSourcesColumns";
import useMirrorSources from "./useMirrorSources";

export default function MirrorSourcesCard({
  onApplied,
  onPanelMirrorChange,
  dockerOnly = true,
}: {
  /** 应用系统加速后回调（供 ConfigTab 刷新 daemon 配置） */
  onApplied?: () => void;
  /** 面板镜像池变化（增删 / 恢复自动后）时回传摘要，供标签页标题同步 */
  onPanelMirrorChange?: (mirror: string) => void;
  /** Kiri 模式下隐藏 daemon.json 系统加速入口 */
  dockerOnly?: boolean;
}) {
  const {
    view,
    loading,
    refreshing,
    selected,
    setSelected,
    ifaceError,
    systemTargets,
    setSystemTargets,
    savingStrategy,
    savingPool,
    pool,
    load,
    handleRefresh,
    addToPool,
    removeFromPool,
    resetPool,
    clearPool,
    handleStrategyChange,
    clearSystem,
  } = useMirrorSources({ onPanelMirrorChange });

  const columns = buildMirrorColumns({
    pool,
    saving: savingPool,
    onAdd: (url) => void addToPool(url),
    onRemove: (host) => void removeFromPool(host),
  });

  return (
    <Card
      size="small"
      title={
        <Space>
          镜像加速源
          <Tooltip title="自动获取自 status.anye.xyz/status/hub（社区维护的可用加速地址列表），面板不保证其长期可用，请按需选用">
            ？
          </Tooltip>
        </Space>
      }
      loading={loading}
      extra={
        <Space>
          {view && view.fetched_at > 0 && (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              更新于 {new Date(view.fetched_at * 1000).toLocaleString()}
            </Typography.Text>
          )}
          {view?.source_url ? (
            <Button
              size="small"
              type="link"
              icon={<LinkOutlined />}
              href={view.source_url}
              target="_blank"
              rel="noreferrer noopener"
            >
              访问官网
            </Button>
          ) : null}
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={refreshing}
            onClick={() => void handleRefresh()}
          >
            刷新
          </Button>
        </Space>
      }
    >
      <Space orientation="vertical" style={{ width: "100%" }} size={12}>
        <MirrorCurrentStatus
          panelMirrors={view?.panel_mirrors ?? []}
          panelMirrorAuto={view?.panel_mirror_auto ?? false}
          maxPool={MAX_MIRROR_POOL}
          savingPool={savingPool}
          systemMirrors={view?.system_mirrors ?? []}
          showSystem={dockerOnly}
          strategy={view?.pull_strategy ?? "parallel"}
          savingStrategy={savingStrategy}
          onAddPanel={addToPool}
          onResetPanel={resetPool}
          onClearPanel={clearPool}
          onRemovePanel={(host) => void removeFromPool(host)}
          onClearSystem={clearSystem}
          onStrategyChange={(strategy) => void handleStrategyChange(strategy)}
        />

        <Table<DockerMirrorSource>
          size="small"
          rowKey="url"
          dataSource={view?.items ?? []}
          columns={columns}
          pagination={false}
          rowSelection={{
            selectedRowKeys: selected,
            onChange: setSelected,
            getCheckboxProps: (row) => ({ disabled: !usableMirrorSource(row) }),
          }}
        />

        <MirrorRawResponse view={view} ifaceError={ifaceError} />

        {dockerOnly ? (
          <Space>
            <Button
              type="primary"
              icon={<ThunderboltOutlined />}
              disabled={selected.length === 0}
              onClick={() =>
                setSystemTargets(
                  (view?.items ?? [])
                    .filter((r) => selected.includes(r.url))
                    .map((r) => r.url),
                )
              }
            >
              应用所选为系统加速（{selected.length}）
            </Button>
            {selected.length > 0 && (
              <Button size="small" type="link" onClick={() => setSelected([])}>
                取消选择
              </Button>
            )}
          </Space>
        ) : (
          <Typography.Text type="secondary">
            Kiri 模式：请在「配置」Tab 中修改镜像源（保存后自动热加载）。
          </Typography.Text>
        )}
      </Space>

      {systemTargets !== null && (
        <SystemMirrorModal
          mirrors={systemTargets}
          onClose={() => setSystemTargets(null)}
          onDone={() => {
            setSelected([]);
            void load();
            onApplied?.();
          }}
        />
      )}
    </Card>
  );
}
