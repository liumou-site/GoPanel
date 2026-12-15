/** 目录绑定确认后的执行与轮询：仅在用户确认预览后调用。 */
import type { Dispatch, SetStateAction } from "react";
import { message } from "antd";
import { addLXCBind, getLXCBinds, removeLXCBind } from "@/api/lxc_bind";
import { applyLXCBindGroup } from "@/api/lxc_bind_group";
import type { LXCBindGroupApplyResult } from "@/types/container/lxc_bind_group";
import type { LXCBindMount } from "@/types/container/lxc_image";
import type { DockerContainerItem } from "@/types/container/response";
import { reportError } from "@/utils/error";
import type { LXCBindPending } from "./LXCBindPreviewModal";

const restartText = (restarted: boolean) =>
  restarted ? "，运行中的容器已重启生效" : "，下次启动容器时生效";

export function useLXCBindExecution({
  setRows,
}: {
  setRows: Dispatch<SetStateAction<LXCBindMount[]>>;
}) {
  const waitBindMode = async (
    name: string,
    row: LXCBindMount,
    readonly: boolean,
  ) => {
    const deadline = Date.now() + 30000;
    while (Date.now() < deadline) {
      try {
        const latest = await getLXCBinds(name);
        setRows(latest);
        const current = latest.find(
          (item) => item.source === row.source && item.target === row.target,
        );
        if (current && Boolean(current.readonly) === readonly) return true;
      } catch {
        // 容器启停会短暂影响本机网络，忽略单次失败继续轮询
      }
      await new Promise((resolve) => setTimeout(resolve, 1200));
    }
    return false;
  };

  const waitGroupApplied = async (
    name: string,
    group: LXCBindPending & { kind: "group" },
  ) => {
    const deadline = Date.now() + 30000;
    while (Date.now() < deadline) {
      try {
        const latest = await getLXCBinds(name);
        setRows(latest);
        const done = group.group.binds.every((bind) => {
          const current = latest.find(
            (item) =>
              item.source === bind.source && item.target === bind.target,
          );
          return (
            current && Boolean(current.readonly) === Boolean(bind.readonly)
          );
        });
        if (done) return true;
      } catch {
        // 容器重启期间允许单次读取失败
      }
      await new Promise((resolve) => setTimeout(resolve, 1200));
    }
    return false;
  };

  const execute = async (
    target: DockerContainerItem,
    pending: LXCBindPending,
  ): Promise<boolean> => {
    try {
      if (pending.kind === "single") {
        if (pending.apply.action === "remove") {
          const result = await removeLXCBind({
            name: target.name,
            source: pending.apply.source,
          });
          message.success(`已移除${restartText(result.restarted)}`);
          return true;
        }
        const request = addLXCBind({
          name: target.name,
          source: pending.apply.source,
          target: pending.apply.target ?? "",
          readonly: pending.apply.readonly,
        });
        if (pending.preview.action === "update") {
          // 启停容器可能让写请求连接中断，以轮询读到的配置为准。
          void request.catch(() => undefined);
          const changed = await waitBindMode(
            target.name,
            {
              source: pending.apply.source,
              target: pending.apply.target ?? "",
              readonly: pending.apply.readonly,
            },
            Boolean(pending.apply.readonly),
          );
          if (!changed) {
            message.error("切换超时，请刷新目录绑定确认实际状态");
            return false;
          }
          message.success(
            `已切换为${pending.apply.readonly ? "只读" : "读写"}模式${restartText(pending.preview.would_restart)}`,
          );
          return true;
        }
        const result = await request;
        message.success(`已添加${restartText(result.restarted)}`);
        return true;
      }

      let result: LXCBindGroupApplyResult | null = null;
      let requestError: unknown = null;
      try {
        result = await applyLXCBindGroup({
          name: target.name,
          group_id: pending.group.id,
        });
      } catch (err) {
        requestError = err;
      }
      const applied = await waitGroupApplied(target.name, pending);
      if (!applied) {
        message.error(reportError(requestError, "应用绑定组失败"));
        return false;
      }
      const outcome = result
        ? result.restarted
          ? "，容器已重启生效"
          : "，下次启动容器时生效"
        : "，配置已生效";
      message.success(`已应用绑定组 ${pending.group.name}${outcome}`);
      return true;
    } catch (err) {
      message.error(reportError(err, "应用目录绑定失败"));
      return false;
    }
  };

  return { execute };
}
