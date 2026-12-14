/** 绑定组管理：列表、新建、编辑与删除。 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Empty,
  Input,
  message,
  Popconfirm,
  Space,
  Table,
  Tag,
  Typography,
} from "antd";
import { DeleteOutlined, EditOutlined, PlusOutlined } from "@ant-design/icons";
import {
  getLXCBindGroups,
  removeLXCBindGroup,
  saveLXCBindGroup,
} from "@/api/lxc_bind_group";
import type {
  LXCBindGroup,
  LXCBindGroupSaveOptions,
} from "@/types/container/lxc_bind_group";
import type { LXCBindMount } from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";
import { LXCBindGroupEditor } from "./LXCBindGroupEditor";

const ABS_PATH = /^\//;

type Draft = {
  id?: number;
  name: string;
  description: string;
  binds: LXCBindMount[];
};

const emptyDraft = (): Draft => ({ name: "", description: "", binds: [] });

/** 绑定组管理器；可嵌入弹窗或独立页签。 */
export function LXCBindGroupManager({ onChanged }: { onChanged?: () => void }) {
  const [groups, setGroups] = useState<LXCBindGroup[]>([]);
  const [loading, setLoading] = useState(false);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [saving, setSaving] = useState(false);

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

  const validate = (value: Draft) => {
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

  return (
    <Space direction="vertical" size={12} style={{ width: "100%" }}>
      {draft ? (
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
            <Input
              placeholder="绑定组名称，如 cache-binds"
              value={draft.name}
              maxLength={64}
              onChange={(e) => setDraft({ ...draft, name: e.target.value })}
            />
            <Input.TextArea
              placeholder="描述（可选），说明这套绑定适用于哪些场景"
              value={draft.description}
              maxLength={255}
              rows={2}
              onChange={(e) =>
                setDraft({ ...draft, description: e.target.value })
              }
            />
            <LXCBindGroupEditor
              binds={draft.binds}
              disabled={saving}
              onChange={(binds) => setDraft({ ...draft, binds })}
            />
            <Button type="primary" loading={saving} onClick={() => void save()}>
              保存绑定组
            </Button>
          </Space>
        </Card>
      ) : null}

      <Card
        size="small"
        title={`绑定组（${groups.length}）`}
        extra={
          <Space>
            <Button
              size="small"
              icon={<PlusOutlined />}
              onClick={() => setDraft(emptyDraft())}
            >
              新建
            </Button>
            <Button size="small" onClick={() => void load()}>
              刷新
            </Button>
          </Space>
        }
      >
        {groups.length === 0 && !loading ? (
          <Empty description="暂无绑定组，新建后可被不同容器复用" />
        ) : (
          <Table<LXCBindGroup>
            rowKey="id"
            size="small"
            loading={loading}
            dataSource={groups}
            pagination={false}
            columns={[
              {
                title: "名称",
                dataIndex: "name",
                render: (value: string) => (
                  <Typography.Text strong>{value}</Typography.Text>
                ),
              },
              {
                title: "描述",
                dataIndex: "description",
                ellipsis: true,
                render: (value?: string) =>
                  value || (
                    <Typography.Text type="secondary">—</Typography.Text>
                  ),
              },
              {
                title: "条目",
                dataIndex: "binds",
                width: 90,
                render: (binds: LXCBindMount[]) => (
                  <Tag
                    color={
                      binds.some((bind) => bind.readonly) ? "orange" : "green"
                    }
                  >
                    {binds.length} 条
                  </Tag>
                ),
              },
              {
                title: "更新时间",
                dataIndex: "updated_at",
                width: 170,
                render: (value: string) => new Date(value).toLocaleString(),
              },
              {
                title: "操作",
                width: 130,
                render: (_, row) => (
                  <Space size={0}>
                    <Button
                      type="link"
                      size="small"
                      icon={<EditOutlined />}
                      onClick={() => edit(row)}
                    >
                      编辑
                    </Button>
                    <Popconfirm
                      title="删除这个绑定组？"
                      description="只删除组配置，不影响已应用该组的容器。"
                      okText="删除"
                      cancelText="取消"
                      onConfirm={() => void remove(row)}
                    >
                      <Button
                        danger
                        type="link"
                        size="small"
                        icon={<DeleteOutlined />}
                      >
                        删除
                      </Button>
                    </Popconfirm>
                  </Space>
                ),
              },
            ]}
          />
        )}
        <Alert
          style={{ marginTop: 12 }}
          type="info"
          showIcon
          message="绑定组是独立模板，应用到容器时会复制配置，不会与容器保持运行时引用。"
        />
      </Card>
    </Space>
  );
}
