/** 目录绑定动作编排：先请求只读预览，用户确认后才执行写操作。 */
import { useEffect, useState } from "react";
import { message } from "antd";
import { getLXCBinds, previewLXCBind } from "@/api/lxc_bind";
import { previewLXCBindGroupApply } from "@/api/lxc_bind_group";
import type { LXCBindGroup } from "@/types/container/lxc_bind_group";
import type {
  LXCBindMount,
  LXCBindPreviewOptions,
} from "@/types/container/lxc_image";
import type { DockerContainerItem } from "@/types/container/response";
import { reportError } from "@/utils/error";
import type { LXCBindPending } from "./LXCBindPreviewModal";
import { useLXCBindExecution } from "./useLXCBindExecution";

const ABS_PATH = /^\//;

export function useLXCBindActions({
  target,
  onDone,
  onApplied,
}: {
  target: DockerContainerItem | null;
  onDone: () => void;
  onApplied?: () => void;
}) {
  const [rows, setRows] = useState<LXCBindMount[]>([]);
  const [loading, setLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [pending, setPending] = useState<LXCBindPending | null>(null);
  const { execute } = useLXCBindExecution({ setRows });

  const load = async (name: string) => {
    setLoading(true);
    try {
      setRows(await getLXCBinds(name));
    } catch (err) {
      message.error(reportError(err, "加载目录绑定失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!target) return;
    let alive = true;
    setLoading(true);
    getLXCBinds(target.name)
      .then((items) => {
        if (alive) setRows(items);
      })
      .catch((err) => {
        if (alive) message.error(reportError(err, "加载目录绑定失败"));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [target]);

  const validPaths = (source: string, targetPath: string) => {
    if (!ABS_PATH.test(source) || !ABS_PATH.test(targetPath)) {
      message.warning("宿主机目录与容器内路径都必须是绝对路径");
      return false;
    }
    if (source.includes("..") || targetPath.includes("..")) {
      message.warning("路径不能包含 ..");
      return false;
    }
    return true;
  };

  const showSinglePreview = async (
    options: LXCBindPreviewOptions,
    apply: Extract<LXCBindPending, { kind: "single" }>["apply"],
  ) => {
    if (!target) return;
    setPreviewing(true);
    try {
      const preview = await previewLXCBind(options);
      if (!preview.would_change) {
        message.info("当前配置无需调整");
        return;
      }
      setPending({ kind: "single", preview, apply });
    } catch (err) {
      message.error(reportError(err, "预览目录绑定失败"));
    } finally {
      setPreviewing(false);
    }
  };

  const requestAddPreview = async (
    source: string,
    targetPath: string,
    readonly: boolean,
  ) => {
    if (!target) return;
    const src = source.trim();
    const dst = targetPath.trim();
    if (!validPaths(src, dst)) return;
    await showSinglePreview(
      { name: target.name, action: "add", source: src, target: dst, readonly },
      { action: "add", source: src, target: dst, readonly },
    );
  };

  const requestTogglePreview = async (row: LXCBindMount) => {
    if (!target) return;
    const readonly = !row.readonly;
    await showSinglePreview(
      {
        name: target.name,
        action: "add",
        source: row.source,
        target: row.target,
        readonly,
      },
      { action: "add", source: row.source, target: row.target, readonly },
    );
  };

  const requestRemovePreview = async (row: LXCBindMount) => {
    if (!target) return;
    await showSinglePreview(
      { name: target.name, action: "remove", source: row.source },
      { action: "remove", source: row.source },
    );
  };

  const requestGroupPreview = async (group: LXCBindGroup) => {
    if (!target) return;
    setPreviewing(true);
    try {
      const preview = await previewLXCBindGroupApply({
        name: target.name,
        group_id: group.id,
      });
      if (!preview.would_change) {
        message.info("绑定组已应用，无需调整");
        return;
      }
      setPending({ kind: "group", preview, group });
    } catch (err) {
      message.error(reportError(err, "预览绑定组应用失败"));
    } finally {
      setPreviewing(false);
    }
  };

  const confirmApply = async () => {
    if (!target || !pending) return;
    setSubmitting(true);
    try {
      const done = await execute(target, pending);
      if (!done) return;
      setPending(null);
      await load(target.name);
      onApplied?.();
      onDone();
    } finally {
      setSubmitting(false);
    }
  };

  return {
    rows,
    loading,
    submitting,
    previewing,
    pending,
    load,
    requestAddPreview,
    requestTogglePreview,
    requestRemovePreview,
    requestGroupPreview,
    confirmApply,
    closePreview: () => setPending(null),
  };
}
