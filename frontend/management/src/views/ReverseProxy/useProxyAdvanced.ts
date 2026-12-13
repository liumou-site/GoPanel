/**
 * 网站高级配置状态管理（自 ProxyForm.tsx 拆分）：
 * 能力清单拉取、表单态合并/清理、SSL 依赖停用、跨引擎切换确认与序列化。
 */
import { useEffect, useRef, useState } from "react";
import { Modal, message } from "antd";
import type { FormInstance } from "antd";
import { getProxyCapabilities } from "@/api/proxy";
import type { ProxyFormData } from "@/types/manager/network/request";
import type { ProxyCapabilitiesResult } from "@/types/manager/network/proxy";
import { parseDeployTarget } from "./ServerMeta";
import {
  type AdvancedState,
  capActive,
  droppedActiveCaps,
  mergeAdvanced,
  parseAdvanced,
  serializeAdvanced,
  SSL_DEPENDENT_CAPS,
} from "./advancedState";

interface Options {
  form: FormInstance<ProxyFormData>;
  open: boolean;
  siteType: string;
  deployTarget?: string;
  sslOn: boolean;
}

export function useProxyAdvanced({
  form,
  open,
  siteType,
  deployTarget,
  sslOn,
}: Options) {
  const [caps, setCaps] = useState<ProxyCapabilitiesResult>({
    engine: "",
    capabilities: [],
  });
  const [advState, setAdvState] = useState<AdvancedState>({});
  // 异步回调里读取最新表单态 / 能力清单（避免闭包过期）
  const advStateRef = useRef(advState);
  advStateRef.current = advState;
  const capsRef = useRef(caps);
  capsRef.current = caps;

  /** 打开表单时重置高级配置（同步更新 ref，供随后能力拉取读取） */
  const resetAdvanced = (raw?: string) => {
    const parsed = parseAdvanced(raw);
    advStateRef.current = parsed;
    setAdvState(parsed);
  };

  // 能力清单随引擎（部署目标）与站点类型变化重新拉取，并合并/清理表单态。
  // 部署目标尚未解析时不请求：后端对空目标按历史默认 caddy 处理，提前请求
  // 会让表单短暂显示 Caddy 专属能力，切到 OpenResty 后还可能残留旧清单。
  useEffect(() => {
    if (!open) return;
    const targetKind = parseDeployTarget(deployTarget || "").kind;
    if (!targetKind) {
      setCaps({ engine: "", capabilities: [] });
      return;
    }
    let cancelled = false;
    getProxyCapabilities(deployTarget || "", siteType)
      .then((res) => {
        if (cancelled) return;
        // 后端已按引擎过滤，这里再按当前目标/类型兜底过滤一次：
        // 任何情况下都不能把别的引擎专属能力渲染到当前部署服务下。
        const effective = {
          engine: targetKind,
          capabilities: res.capabilities.filter(
            (c) =>
              (c.engines || []).includes(targetKind) &&
              (c.site_types || []).includes(siteType),
          ),
        };
        const dropped = droppedActiveCaps(
          advStateRef.current,
          effective.capabilities,
        );
        if (dropped.length) {
          const labels = dropped.map(
            (k) =>
              capsRef.current.capabilities.find((c) => c.key === k)?.label || k,
          );
          message.warning(
            `已清除当前服务/类型不支持的高级配置：${labels.join("、")}`,
          );
        }
        setCaps(effective);
        setAdvState((prev) => mergeAdvanced(prev, effective.capabilities));
      })
      .catch(() => {
        if (!cancelled) setCaps({ engine: "", capabilities: [] });
      });
    return () => {
      cancelled = true;
    };
  }, [open, deployTarget, siteType]);

  // SSL 关闭时自动停用依赖 SSL 的能力（与后端校验口径一致，避免提交被拦）
  useEffect(() => {
    if (!open || sslOn) return;
    const dropped = SSL_DEPENDENT_CAPS.filter(
      (k) => advState[k]?.enabled === true,
    );
    if (!dropped.length) return;
    setAdvState((prev) => {
      const next = { ...prev };
      for (const k of dropped) next[k] = { ...next[k], enabled: false };
      return next;
    });
    message.info("SSL 已关闭，HTTPS 跳转 / HSTS / TLS 选项已自动停用");
  }, [sslOn, open, advState]);

  /** 服务选中：跨引擎且已有生效高级配置时先确认清除，再写值 */
  const handleTargetChange = (key: string, commit: (k: string) => void) => {
    const oldKey = form.getFieldValue("deploy_target") as string | undefined;
    const oldEngine = parseDeployTarget(oldKey || "").kind;
    const newEngine = parseDeployTarget(key).kind;
    const hasActive = Object.entries(advStateRef.current).some(([k, v]) =>
      capActive(k, v),
    );
    if (oldEngine === newEngine || !hasActive) {
      commit(key);
      return;
    }
    getProxyCapabilities(key, siteType)
      .then((res) => {
        const dropped = droppedActiveCaps(
          advStateRef.current,
          res.capabilities,
        );
        if (!dropped.length) {
          commit(key);
          return;
        }
        const labels = dropped.map(
          (k) =>
            capsRef.current.capabilities.find((c) => c.key === k)?.label || k,
        );
        Modal.confirm({
          title: "切换部署服务将清除部分高级配置",
          content: `目标引擎不支持：${labels.join("、")}。继续切换将清除这些配置。`,
          okText: "切换并清除",
          cancelText: "取消",
          onOk: () => {
            commit(key);
            setAdvState((prev) => mergeAdvanced(prev, res.capabilities));
          },
        });
      })
      .catch(() => commit(key));
  };

  /** 序列化当前高级配置为 advanced_config JSON（提交 / 预览用） */
  const serialize = () =>
    serializeAdvanced(advStateRef.current, capsRef.current.capabilities);

  return {
    caps,
    advState,
    setAdvState,
    resetAdvanced,
    handleTargetChange,
    serialize,
  };
}
