/** Docker 构建器标签页：列表 + 详情抽屉 + 新建 / 切换 / 启停 / 清理缓存 / 删除 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { Table, message } from "antd";
import {
  bootstrapDockerBuilder,
  getDockerBuilders,
  pruneDockerBuilder,
  removeDockerBuilder,
  stopDockerBuilder,
  useDockerBuilder,
} from "@/api/container_builder";
import type { DockerBuilder } from "@/types/container/builder";
import { reportError } from "@/utils/error";
import EngineScopeTip from "./EngineScopeTip";
import BuildersToolbar from "./BuildersToolbar";
import { BuilderColumns } from "./BuilderColumns";
import BuilderCreateModal from "./BuilderCreateModal";
import BuilderDetailDrawer from "./BuilderDetailDrawer";
import "./container.css";

export default function BuildersTab() {
  const [rows, setRows] = useState<DockerBuilder[]>([]);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [applied, setApplied] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [detailName, setDetailName] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getDockerBuilders());
    } catch (e) {
      message.error(reportError(e, "加载构建器列表失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const runAction = useCallback(
    async (fn: () => Promise<unknown>, successText: string) => {
      try {
        await fn();
        message.success(successText);
        await load();
      } catch (e) {
        message.error(reportError(e));
      }
    },
    [load],
  );

  const onUse = (r: DockerBuilder) => {
    runAction(() => useDockerBuilder(r.name), `构建器 ${r.name} 已设为当前`);
  };
  const onBootstrap = (r: DockerBuilder) => {
    runAction(() => bootstrapDockerBuilder(r.name), `构建器 ${r.name} 已启动`);
  };
  const onStop = (r: DockerBuilder) => {
    runAction(() => stopDockerBuilder(r.name), `构建器 ${r.name} 已停止`);
  };
  const onPrune = (r: DockerBuilder) => {
    runAction(() => pruneDockerBuilder(r.name), `构建器 ${r.name} 缓存已清理`);
  };
  const onRemove = (r: DockerBuilder) => {
    runAction(async () => {
      await removeDockerBuilder(r.name);
      if (detailName === r.name) setDetailName(null);
    }, `构建器 ${r.name} 已删除`);
  };

  const visible = useMemo(() => {
    const kw = applied.trim().toLowerCase();
    if (!kw) return rows;
    return rows.filter((r) => {
      const haystacks = [
        r.name,
        r.driver,
        r.status,
        ...r.nodes.map((n) => `${n.name} ${n.endpoint} ${n.status}`),
      ];
      return haystacks.join(" ").toLowerCase().includes(kw);
    });
  }, [rows, applied]);

  const detail = useMemo(
    () => rows.find((r) => r.name === detailName) ?? null,
    [rows, detailName],
  );

  return (
    <div>
      <EngineScopeTip resources="构建器" />
      <BuildersToolbar
        keyword={keyword}
        onKeywordChange={setKeyword}
        onSearch={() => setApplied(keyword)}
        onRefresh={load}
        onCreate={() => setCreateOpen(true)}
      />
      <Table
        rowKey="name"
        columns={BuilderColumns({
          onView: (r) => setDetailName(r.name),
          onUse,
          onBootstrap,
          onStop,
          onPrune,
          onRemove,
        })}
        dataSource={visible}
        loading={loading}
        size="small"
        scroll={{ x: 1100 }}
        pagination={false}
      />
      <BuilderDetailDrawer
        open={detailName !== null}
        detail={detail}
        onClose={() => setDetailName(null)}
      />
      <BuilderCreateModal
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onCreated={load}
      />
    </div>
  );
}
