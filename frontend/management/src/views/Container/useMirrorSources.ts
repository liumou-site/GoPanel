/**
 * 镜像加速源的数据与操作逻辑：拉取/刷新加速源、维护面板镜像池、
 * 切换拉取策略、触发系统加速确认。供 MirrorSourcesCard 渲染使用。
 */
import { useEffect, useState } from "react";
import { App } from "antd";
import {
  getDockerMirrorSources,
  refreshDockerMirrorSources,
  saveDockerMirrorPool,
  saveDockerPullStrategy,
} from "@/api/container_daemon";
import type { DockerMirrorSourcesView } from "@/types/container/response";
import { reportError } from "@/utils/error";
import {
  MAX_MIRROR_POOL,
  isMirrorPoolHost,
  mirrorPoolHost,
} from "./MirrorSourcesColumns";

export default function useMirrorSources({
  onPanelMirrorChange,
}: {
  /** 面板镜像池变化（增删 / 恢复自动后）时回传摘要，供标签页标题同步 */
  onPanelMirrorChange?: (mirror: string) => void;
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
  /** 镜像池保存中（禁用增删按钮，避免并发覆盖） */
  const [savingPool, setSavingPool] = useState(false);

  const load = async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const view = await getDockerMirrorSources();
      setView(view);
      setIfaceError("");
      // 标签页角标：镜像池多站点时展示数量，单站点直接展示地址
      const pool = view.panel_mirrors?.filter(Boolean) ?? [];
      onPanelMirrorChange?.(
        pool.length > 1 ? `${pool.length} 个站点` : (pool[0] ?? ""),
      );
    } catch (e) {
      // 接口本身失败（面板请求出错 / 后端没返回原始响应）也要把原文留在页面上，
      // 不能只弹一个 3 秒就消失的 toast
      setView(null);
      setIfaceError(reportError(e, "读取镜像加速源"));
    } finally {
      if (!silent) setLoading(false);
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

  /** 当前镜像池（主机[:端口]，按尝试顺序） */
  const pool = view?.panel_mirrors?.filter(Boolean) ?? [];

  const savePool = async (
    mirrors: string[],
    auto: boolean,
    okText: string,
  ): Promise<boolean> => {
    setSavingPool(true);
    try {
      await saveDockerMirrorPool(mirrors, auto);
      message.success(okText);
      await load(true);
      return true;
    } catch (e) {
      reportError(e, "保存镜像池");
      return false;
    } finally {
      setSavingPool(false);
    }
  };

  /** 加入镜像池：支持表格里的加速源 URL 与输入框里的主机[:端口]。 */
  const addToPool = async (raw: string): Promise<boolean> => {
    if (savingPool) return false;
    const host = mirrorPoolHost(raw);
    if (!isMirrorPoolHost(host)) {
      message.warning(
        "请输入合法的镜像站地址，如 docker.1ms.run 或 https://docker.1ms.run",
      );
      return false;
    }
    if (pool.includes(host)) {
      message.info(`${host} 已在镜像池中`);
      return false;
    }
    if (pool.length >= MAX_MIRROR_POOL) {
      message.warning(`镜像池最多 ${MAX_MIRROR_POOL} 个站点，请先移出其它站点`);
      return false;
    }
    return savePool([...pool, host], false, `已加入镜像池：${host}`);
  };

  const removeFromPool = async (host: string) => {
    if (savingPool) return;
    const next = pool.filter((item) => item !== host);
    await savePool(
      next,
      false,
      next.length === 0
        ? `已移出镜像池：${host}（池已空，拉取直连）`
        : `已移出镜像池：${host}`,
    );
  };

  const resetPool = () => {
    modal.confirm({
      title: "恢复自动站点池",
      content:
        "将丢弃当前手动维护的镜像池，改为自动使用「在线且免登录」的加速站点，立即生效。",
      okText: "恢复",
      onOk: () => savePool([], true, "已恢复自动站点池"),
    });
  };

  const clearPool = () => {
    modal.confirm({
      title: "清空镜像池",
      content: "清空后面板发起的镜像拉取将直连 Docker Hub，立即生效。",
      okText: "清空",
      okButtonProps: { danger: true },
      onOk: () => savePool([], false, "镜像池已清空，拉取直连"),
    });
  };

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

  return {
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
  };
}
