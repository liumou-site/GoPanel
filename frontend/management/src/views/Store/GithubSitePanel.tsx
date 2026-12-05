/**
 * GitHub 加速站点管理表格：内置 / 动态 / 自定义站点统一展示。
 * 自定义站点支持新增、编辑、删除、启停与单站检测；内置与动态节点只读。
 */
import {
  App,
  Button,
  Card,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import {
  PlusOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import {
  checkAllGithubSites,
  checkGithubSite,
  deleteGithubSite,
  getGithubSites,
  updateGithubSite,
} from "@/api/github_accel";

import type {
  GithubAccelSiteView,
  GithubSiteInput,
} from "@/types/manager/settings/github_accel";
import { reportError } from "@/utils/error";
import GithubSiteModal from "./GithubSiteModal";

const sourceMeta: Record<
  GithubAccelSiteView["source"],
  { label: string; color: string }
> = {
  custom: { label: "自定义", color: "blue" },
  builtin: { label: "内置", color: "green" },
  dynamic: { label: "动态", color: "purple" },
};

const onlineMeta: Record<
  GithubAccelSiteView["online"],
  { label: string; color: string }
> = {
  on: { label: "在线", color: "success" },
  off: { label: "离线", color: "error" },
  unknown: { label: "未检测", color: "default" },
};

export default function GithubSitePanel() {
  const { message, modal } = App.useApp();
  const [rows, setRows] = useState<GithubAccelSiteView[]>([]);
  const [loading, setLoading] = useState(true);
  const [acting, setActing] = useState("");
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<GithubAccelSiteView | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getGithubSites());
    } catch (err) {
      message.error(reportError(err, "读取加速站点失败"));
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => {
    void load();
  }, [load]);

  const withAction = useCallback(
    async (key: string, action: () => Promise<unknown>, done?: string) => {
      setActing(key);
      try {
        await action();
        if (done) {
          message.success(done);
        }
        await load();
      } catch (err) {
        message.error(reportError(err, "操作失败"));
      } finally {
        setActing("");
      }
    },
    [load, message],
  );

  const removeSite = (site: GithubAccelSiteView) => {
    modal.confirm({
      title: "删除加速站点",
      content: `确认删除「${site.name}」？删除后下载候选不再包含该站点。`,
      okText: "删除",
      okButtonProps: { danger: true },
      onOk: () =>
        withAction(
          `delete-${site.uuid}`,
          () => deleteGithubSite(site.uuid),
          "站点已删除",
        ),
    });
  };

  const columns = [
    { title: "名称", dataIndex: "name", key: "name" },
    { title: "地址", dataIndex: "prefix", key: "prefix" },
    {
      title: "来源",
      dataIndex: "source",
      key: "source",
      width: 90,
      render: (source: GithubAccelSiteView["source"]) => (
        <Tag color={sourceMeta[source]?.color}>
          {sourceMeta[source]?.label || source}
        </Tag>
      ),
    },
    {
      title: "状态",
      key: "online",
      width: 130,
      render: (_: unknown, row: GithubAccelSiteView) => {
        const meta = onlineMeta[row.online] || onlineMeta.unknown;
        const title = row.last_check_at
          ? `最近检测：${new Date(row.last_check_at * 1000).toLocaleString()}${
              row.latency_ms ? ` · ${row.latency_ms}ms` : ""
            }${row.error ? ` · ${row.error}` : ""}`
          : "尚未检测";
        return (
          <Tooltip title={title}>
            <Tag color={meta.color}>{meta.label}</Tag>
          </Tooltip>
        );
      },
    },
    {
      title: "失败次数",
      dataIndex: "fail_count",
      key: "fail_count",
      width: 90,
    },
    {
      title: "操作",
      key: "actions",
      width: 210,
      render: (_: unknown, row: GithubAccelSiteView) => {
        const busy =
          acting === `check-${row.uuid}` || acting === `toggle-${row.uuid}`;
        return (
          <Space size={4} wrap>
            {row.uuid ? (
              <>
                <Button
                  size="small"
                  disabled={busy}
                  onClick={() =>
                    void withAction(
                      `check-${row.uuid}`,
                      () => checkGithubSite(row.uuid),
                      "检测完成",
                    )
                  }
                >
                  检测
                </Button>
                <Button
                  size="small"
                  disabled={busy}
                  onClick={() => {
                    setEditing(row);
                    setModalOpen(true);
                  }}
                >
                  编辑
                </Button>
                <Button
                  size="small"
                  disabled={busy}
                  onClick={() => {
                    const payload: GithubSiteInput = {
                      name: row.name,
                      prefix: row.prefix,
                      enabled: !row.enabled,
                    };
                    void withAction(
                      `toggle-${row.uuid}`,
                      () => updateGithubSite(row.uuid, payload),
                      row.enabled ? "已停用" : "已启用",
                    );
                  }}
                >
                  {row.enabled ? "停用" : "启用"}
                </Button>
                <Button
                  size="small"
                  danger
                  disabled={busy}
                  onClick={() => removeSite(row)}
                >
                  删除
                </Button>
              </>
            ) : (
              <Typography.Text type="secondary">只读</Typography.Text>
            )}
          </Space>
        );
      },
    },
  ];

  return (
    <Card
      size="small"
      title="加速站点"
      extra={
        <Space>
          <Button
            size="small"
            icon={<PlusOutlined />}
            onClick={() => {
              setEditing(null);
              setModalOpen(true);
            }}
          >
            添加站点
          </Button>
          <Button
            size="small"
            icon={<ThunderboltOutlined />}
            loading={acting === "check-all"}
            onClick={() =>
              void withAction(
                "check-all",
                () => checkAllGithubSites(),
                "全量检测完成",
              )
            }
          >
            全部检测
          </Button>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            onClick={() => void load()}
          >
            刷新
          </Button>
        </Space>
      }
    >
      <Table
        size="small"
        rowKey={(row) => row.uuid || row.prefix}
        loading={loading}
        dataSource={rows}
        columns={columns}
        pagination={false}
      />
      <Typography.Paragraph
        type="secondary"
        style={{ marginTop: 12, marginBottom: 0 }}
      >
        自定义站点下载失败达到阈值后进入冷却期并自动跳过，冷却到期后半开探测成功即恢复；直连始终兜底。
      </Typography.Paragraph>
      <GithubSiteModal
        open={modalOpen}
        site={editing}
        onClose={() => setModalOpen(false)}
        onSaved={() => {
          setModalOpen(false);
          void load();
        }}
      />
    </Card>
  );
}
