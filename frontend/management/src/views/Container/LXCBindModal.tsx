/** 目录绑定编辑弹窗：列出 / 新增 / 移除 / 应用绑定组。 */
import { useEffect, useState } from "react";
import { Alert, Button, Checkbox, Input, message, Modal, Space } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import { addLXCBind, getLXCBinds, removeLXCBind } from "@/api/lxc_bind";
import { applyLXCBindGroup } from "@/api/lxc_bind_group";
import type {
  LXCBindGroup,
  LXCBindGroupApplyResult,
} from "@/types/container/lxc_bind_group";
import type { DockerContainerItem } from "@/types/container/response";
import type { LXCBindMount } from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";
import { LXCBindGroupManageModal } from "./LXCBindGroupManageModal";
import { LXCBindGroupPicker } from "./LXCBindGroupPicker";
import { LXCBindTable } from "./LXCBindTable";

const ABS_PATH = /^\//;

export function LXCBindModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const [rows, setRows] = useState<LXCBindMount[]>([]);
  const [loading, setLoading] = useState(false);
  const [source, setSource] = useState("");
  const [targetPath, setTargetPath] = useState("");
  const [readonly, setReadonly] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [manageOpen, setManageOpen] = useState(false);
  const [groupsReload, setGroupsReload] = useState(0);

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
    setSource("");
    setTargetPath("");
    setReadonly(false);
    void load(target.name);
  }, [target]);

  const add = async () => {
    if (!target) return;
    const src = source.trim();
    const dst = targetPath.trim();
    if (!ABS_PATH.test(src) || !ABS_PATH.test(dst)) {
      message.warning("宿主机目录与容器内路径都必须是绝对路径");
      return;
    }
    if (src.includes("..") || dst.includes("..")) {
      message.warning("路径不能包含 ..");
      return;
    }
    setSubmitting(true);
    try {
      await addLXCBind({
        name: target.name,
        source: src,
        target: dst,
        readonly,
      });
      message.success(
        target.state === "running"
          ? "已添加，运行中的容器已重启生效"
          : "已添加，下次启动容器时生效",
      );
      setSource("");
      setTargetPath("");
      setReadonly(false);
      await load(target.name);
      onDone();
    } catch (err) {
      message.error(reportError(err, "添加目录绑定失败"));
    } finally {
      setSubmitting(false);
    }
  };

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
        if (current && current.readonly === readonly) return true;
      } catch {
        // 容器启停会短暂影响本机网络，忽略单次失败继续轮询
      }
      await new Promise((resolve) => setTimeout(resolve, 1200));
    }
    return false;
  };

  const toggleMode = async (row: LXCBindMount) => {
    if (!target) return;
    const expectReadOnly = !row.readonly;
    setSubmitting(true);
    try {
      const request = addLXCBind({
        name: target.name,
        source: row.source,
        target: row.target,
        readonly: expectReadOnly,
      });
      // 启停容器可能让本机浏览器的写请求连接中断；以轮询读到的配置为准。
      void request.catch(() => undefined);
      const changed = await waitBindMode(target.name, row, expectReadOnly);
      if (!changed) {
        message.error("切换超时，请刷新目录绑定确认实际状态");
        return;
      }
      message.success(expectReadOnly ? "已切换为只读模式" : "已切换为读写模式");
      onDone();
    } finally {
      setSubmitting(false);
    }
  };

  const remove = async (row: LXCBindMount) => {
    if (!target) return;
    setSubmitting(true);
    try {
      await removeLXCBind({ name: target.name, source: row.source });
      message.success(
        target.state === "running"
          ? "已移除，运行中的容器已重启生效"
          : "已移除，下次启动容器时生效",
      );
      await load(target.name);
      onDone();
    } catch (err) {
      message.error(reportError(err, "移除目录绑定失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const waitGroupApplied = async (name: string, group: LXCBindGroup) => {
    const deadline = Date.now() + 30000;
    while (Date.now() < deadline) {
      try {
        const latest = await getLXCBinds(name);
        setRows(latest);
        const done = group.binds.every((bind) => {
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

  const applyGroup = async (group: LXCBindGroup) => {
    if (!target) return;
    setSubmitting(true);
    let requestError: unknown = null;
    let result: LXCBindGroupApplyResult | null = null;
    try {
      try {
        result = await applyLXCBindGroup({
          name: target.name,
          group_id: group.id,
        });
      } catch (err) {
        requestError = err;
      }
      // 请求可能因容器重启导致连接中断，最终以配置轮询结果为准。
      const applied = await waitGroupApplied(target.name, group);
      if (!applied) {
        message.error(reportError(requestError, "应用绑定组失败"));
        return;
      }
      const changes: string[] = [];
      if (result?.added.length) changes.push(`新增 ${result.added.length} 条`);
      if (result?.updated.length)
        changes.push(`更新 ${result.updated.length} 条`);
      if (result?.skipped.length)
        changes.push(`跳过 ${result.skipped.length} 条`);
      const summary = changes.length ? `（${changes.join("，")}）` : "";
      const outcome = result
        ? result.restarted
          ? "，容器已重启生效"
          : result.added.length + result.updated.length > 0
            ? "，容器未运行，下次启动生效"
            : "，配置无变化，无需重启"
        : "，配置已生效";
      message.success(`已应用绑定组 ${group.name}${summary}${outcome}`);
      onDone();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <Modal
        title={`目录绑定${target ? ` · ${target.name}` : ""}`}
        open={!!target}
        width={860}
        footer={null}
        onCancel={onClose}
        destroyOnHidden
      >
        <Space direction="vertical" size={12} style={{ width: "100%" }}>
          <Alert
            type="info"
            showIcon
            message="面板只写入 lxc.mount.entry，不会创建或删除宿主机目录"
            description="默认读写；运行中的容器修改后会自动重启使配置生效，源目录被删除后挂载会失效。"
          />
          <LXCBindGroupPicker
            actionLabel="应用绑定组"
            loading={submitting}
            refreshKey={groupsReload}
            onAction={(group) => void applyGroup(group)}
            onManage={() => setManageOpen(true)}
          />
          <Space.Compact style={{ width: "100%" }}>
            <Input
              style={{ width: "36%" }}
              placeholder="宿主机目录绝对路径，如 /vdb/data"
              value={source}
              onChange={(e) => setSource(e.target.value)}
            />
            <Input
              style={{ width: "30%" }}
              placeholder="容器内路径，如 /data"
              value={targetPath}
              onChange={(e) => setTargetPath(e.target.value)}
            />
            <Checkbox
              checked={readonly}
              onChange={(e) => setReadonly(e.target.checked)}
              style={{ margin: "0 12px", alignSelf: "center" }}
            >
              只读
            </Checkbox>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              loading={submitting}
              onClick={() => void add()}
            >
              添加
            </Button>
          </Space.Compact>
          <LXCBindTable
            rows={rows}
            loading={loading}
            submitting={submitting}
            onToggle={(row) => void toggleMode(row)}
            onRemove={(row) => void remove(row)}
          />
        </Space>
      </Modal>
      <LXCBindGroupManageModal
        open={manageOpen}
        onClose={() => setManageOpen(false)}
        onChanged={() => setGroupsReload((value) => value + 1)}
      />
    </>
  );
}
