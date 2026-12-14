/** 绑定组管理：列表、检索、分页与新建 / 编辑 / 删除。 */
import { useEffect, useMemo, useState } from "react";
import { Button, Card, Input, message, Modal, Space } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import {
  getLXCBindGroups,
  removeLXCBindGroup,
  saveLXCBindGroup,
} from "@/api/lxc_bind_group";
import type {
  LXCBindGroup,
  LXCBindGroupSaveOptions,
} from "@/types/container/lxc_bind_group";
import { reportError } from "@/utils/error";
import {
  emptyLXCBindGroupDraft,
  LXCBindGroupForm,
  type LXCBindGroupDraft,
} from "./LXCBindGroupForm";
import { LXCBindGroupTable } from "./LXCBindGroupTable";

const ABS_PATH = /^\//;

/** 绑定组管理器；formMode=modal 时新建/编辑在弹窗中完成，inline 仅用于已处于弹窗的场景。 */
export function LXCBindGroupManager({
  onChanged,
  formMode = "modal",
}: {
  onChanged?: () => void;
  formMode?: "modal" | "inline";
}) {
  const [groups, setGroups] = useState<LXCBindGroup[]>([]);
  const [loading, setLoading] = useState(false);
  const [draft, setDraft] = useState<LXCBindGroupDraft | null>(null);
  const [saving, setSaving] = useState(false);
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);

  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase();
    if (!keyword) return groups;
    return groups.filter((group) => {
      if (group.name.toLowerCase().includes(keyword)) return true;
      if ((group.description ?? "").toLowerCase().includes(keyword))
        return true;
      return group.binds.some(
        (bind) =>
          bind.source.toLowerCase().includes(keyword) ||
          bind.target.toLowerCase().includes(keyword),
      );
    });
  }, [groups, query]);

  useEffect(() => {
    setPage(1);
  }, [query]);

  const load = async () => {
    setLoading(true);
    try {
      setGroups(await getLXCBindGroups());
    } catch (err) {
      message.error(reportError(err, "加载绑定组失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const validate = (value: LXCBindGroupDraft) => {
    if (!value.name.trim()) return "请填写绑定组名称";
    if (value.binds.length === 0) return "至少添加一条目录绑定";
    for (const bind of value.binds) {
      const source = bind.source.trim();
      const target = bind.target.trim();
      if (!ABS_PATH.test(source) || !ABS_PATH.test(target)) {
        return "宿主机目录与容器内路径都必须是绝对路径";
      }
      if (source.includes("..") || target.includes("..")) {
        return "路径不能包含 ..";
      }
    }
    const sources = new Set<string>();
    const targets = new Set<string>();
    for (const bind of value.binds) {
      const source = bind.source.trim();
      const target = bind.target.trim();
      if (sources.has(source)) return `宿主机目录 ${source} 重复`;
      if (targets.has(target)) return `容器内路径 ${target} 重复`;
      sources.add(source);
      targets.add(target);
    }
    return "";
  };

  const save = async () => {
    if (!draft) return;
    const error = validate(draft);
    if (error) {
      message.warning(error);
      return;
    }
    const payload: LXCBindGroupSaveOptions = {
      id: draft.id,
      name: draft.name.trim(),
      description: draft.description.trim() || undefined,
      binds: draft.binds.map((row) => ({
        source: row.source.trim(),
        target: row.target.trim(),
        readonly: Boolean(row.readonly),
      })),
    };
    setSaving(true);
    try {
      await saveLXCBindGroup(payload);
      message.success(draft.id ? "绑定组已更新" : "绑定组已创建");
      setDraft(null);
      await load();
      onChanged?.();
    } catch (err) {
      message.error(reportError(err, "保存绑定组失败"));
    } finally {
      setSaving(false);
    }
  };

  const remove = async (row: LXCBindGroup) => {
    try {
      await removeLXCBindGroup(row.id);
      message.success(`绑定组 ${row.name} 已删除`);
      if (draft?.id === row.id) setDraft(null);
      await load();
      onChanged?.();
    } catch (err) {
      message.error(reportError(err, "删除绑定组失败"));
    }
  };

  const edit = (row: LXCBindGroup) => {
    setDraft({
      id: row.id,
      name: row.name,
      description: row.description ?? "",
      binds: row.binds.map((bind) => ({ ...bind })),
    });
  };

  const formFields = draft ? (
    <LXCBindGroupForm
      draft={draft}
      saving={saving}
      onChange={(next) => setDraft(next)}
    />
  ) : null;

  return (
    <Space direction="vertical" size={12} style={{ width: "100%" }}>
      {draft && formMode === "inline" ? (
        <Card
          size="small"
          title={draft.id ? `编辑绑定组 #${draft.id}` : "新建绑定组"}
          extra={
            <Button size="small" onClick={() => setDraft(null)}>
              取消
            </Button>
          }
        >
          <Space direction="vertical" size={10} style={{ width: "100%" }}>
            {formFields}
            <Button type="primary" loading={saving} onClick={() => void save()}>
              保存绑定组
            </Button>
          </Space>
        </Card>
      ) : null}

      <Modal
        title={draft?.id ? `编辑绑定组 #${draft.id}` : "新建绑定组"}
        open={formMode === "modal" && draft !== null}
        width={760}
        okText="保存绑定组"
        cancelText="取消"
        confirmLoading={saving}
        closable={!saving}
        maskClosable={!saving}
        onCancel={() => {
          if (!saving) setDraft(null);
        }}
        onOk={() => void save()}
        destroyOnHidden
      >
        {formFields}
      </Modal>

      <Card
        size="small"
        title={
          query.trim()
            ? `绑定组（匹配 ${filtered.length} / 共 ${groups.length}）`
            : `绑定组（${groups.length}）`
        }
        extra={
          <Space wrap size={8}>
            <Input.Search
              allowClear
              placeholder="搜索名称、描述或挂载路径"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              style={{ width: 250 }}
            />
            <Button
              size="small"
              icon={<PlusOutlined />}
              onClick={() => setDraft(emptyLXCBindGroupDraft())}
            >
              新建
            </Button>
            <Button size="small" onClick={() => void load()}>
              刷新
            </Button>
          </Space>
        }
      >
        <LXCBindGroupTable
          groups={filtered}
          loading={loading}
          query={query}
          page={page}
          pageSize={pageSize}
          onPageChange={(nextPage, nextPageSize) => {
            setPage(nextPage);
            setPageSize(nextPageSize);
          }}
          onEdit={edit}
          onRemove={(row) => void remove(row)}
        />
      </Card>
    </Space>
  );
}
