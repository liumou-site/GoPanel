/**
 * 镜像加速源卡片：自动获取可用加速源（status.anye.xyz）+ 一键应用。
 *
 * 两种落点，各自生效口径不同，界面上分开说清楚：
 *  - 面板加速：写入面板镜像站，面板发起的拉取自动拼接，立即生效、不动引擎；
 *  - 系统加速：写入 daemon.json 的 registry-mirrors 并安全重启 Docker（需逐字
 *    输入「确认重启」，重启会短暂停掉容器）。确认与结果弹窗见 SystemMirrorModal。
 */
import { useEffect, useState } from "react";
import { App, Button, Card, Space, Table, Tooltip, Typography } from "antd";
import {
  LinkOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import {
  applyDockerMirrorPanel,
  getDockerMirrorSources,
  refreshDockerMirrorSources,
  saveDockerPullStrategy,
} from "@/api/container_daemon";
import type {
  DockerMirrorSource,
  DockerMirrorSourcesView,
} from "@/types/container/response";
import { reportError } from "@/utils/error";
import MirrorRawResponse from "./MirrorRawResponse";
import MirrorCurrentStatus from "./MirrorCurrentStatus";
import SystemMirrorModal from "./SystemMirrorModal";
import buildMirrorColumns, { usableMirrorSource } from "./MirrorSourcesColumns";

export default function MirrorSourcesCard({
  onApplied,
  onPanelMirrorChange,
  dockerOnly = true,
}: {
  /** 应用系统加速后回调（供 ConfigTab 刷新 daemon 配置） */
  onApplied?: () => void;
  /** 面板加速地址变化（应用 / 清除后）时回传，供标签页标题同步 */
  onPanelMirrorChange?: (mirror: string) => void;
  /** Kiri 模式下隐藏 daemon.json 系统加速入口 */
  dockerOnly?: boolean;
}) {
  const { message, modal } = App.useApp();
  const [view, setView] = useState<DockerMirrorSourcesView | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [selected, setSelected] = useState<React.Key[]>([]);
  /** 接口级失败原文（后端连原始响应都没给出时才有值） */
  const [ifaceError, setIfaceError] = useState("");
  /** 待应用的系统加速地址（非空时弹确认窗） */
  const [systemTargets, setSystemTargets] = useState<string[] | null>(null);
  /** 拉取策略保存中（避免连点） */
  const [savingStrategy, setSavingStrategy] = useState(false);

  const load = async () => {
    setLoading(true);
    try {
      const view = await getDockerMirrorSources();
      setView(view);
      setIfaceError("");
      onPanelMirrorChange?.(view.panel_mirror);
    } catch (e) {
      // 接口本身失败（面板请求出错 / 后端没返回原始响应）也要把原文留在页面上，
      // 不能只弹一个 3 秒就消失的 toast
      setView(null);
      setIfaceError(reportError(e, "读取镜像加速源"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const handleRefresh = async () => {
    setRefreshing(true);
    try {
      const res = await refreshDockerMirrorSources();
      // 只合并数据，不给「已刷新」这类结论 —— 刷新成没成看下面的原始响应
      setView((prev) =>
        prev
          ? {
              ...prev,
              items: res.items,
              fetched_at: res.fetched_at,
              upstream_url: res.upstream_url,
              upstream_status: res.upstream_status,
              raw_response: res.raw_response,
              raw_error: res.raw_error,
              from_cache: res.from_cache,
            }
          : prev,
      );
      setIfaceError("");
    } catch (e) {
      reportError(e, "刷新镜像加速源");
    } finally {
      setRefreshing(false);
    }
  };

  const applyPanel = async (url: string) => {
    const action = url ? "设为面板加速" : "清除面板加速";
    const desc = url
      ? `面板发起的镜像拉取将自动拼接 ${url}（立即生效，无需重启 Docker）。`
      : "面板发起的镜像拉取将恢复直连 Docker Hub（立即生效）。";
    modal.confirm({
      title: action,
      content: desc,
      okText: url ? "应用" : "清除",
      onOk: async () => {
        try {
          await applyDockerMirrorPanel(url);
          message.success(url ? "面板加速已生效" : "已清除面板加速");
          await load();
        } catch (e) {
          reportError(e, url ? "应用面板加速" : "清除面板加速");
        }
      },
    });
  };

  const clearPanel = () => void applyPanel("");

  const handleStrategyChange = async (strategy: string) => {
    if (!strategy || strategy === view?.pull_strategy) return;
    setSavingStrategy(true);
    try {
      await saveDockerPullStrategy(strategy);
      setView((prev) => (prev ? { ...prev, pull_strategy: strategy } : prev));
      message.success(
        strategy === "serial" ? "已切换为串行兜底" : "已切换为并行多站竞速",
      );
    } catch (e) {
      reportError(e, "保存拉取策略");
    } finally {
      setSavingStrategy(false);
    }
  };

  const clearSystem = () => {
    modal.confirm({
      title: "清除系统加速",
      content: "将移除 daemon.json 的 registry-mirrors 并重启 Docker 生效。",
      okText: "清除",
      onOk: () => setSystemTargets([]),
    });
  };

  const columns = buildMirrorColumns((url) => void applyPanel(url));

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
          panelMirror={view?.panel_mirror ?? ""}
          systemMirrors={view?.system_mirrors ?? []}
          showSystem={dockerOnly}
          strategy={view?.pull_strategy ?? "parallel"}
          savingStrategy={savingStrategy}
          onClearPanel={clearPanel}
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
