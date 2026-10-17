/**
 * 镜像加速源卡片：自动获取可用加速源（status.anye.xyz）+ 一键应用。
 *
 * 两种落点，各自生效口径不同，界面上分开说清楚：
 *  - 面板加速：写入面板镜像站，面板发起的拉取自动拼接，立即生效、不动引擎；
 *  - 系统加速：写入 daemon.json 的 registry-mirrors 并安全重启 Docker（需逐字
 *    输入「确认重启」，重启会短暂停掉容器）。确认与结果弹窗见 SystemMirrorModal。
 */
import { useEffect, useState } from "react";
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
import { LinkOutlined, ReloadOutlined, ThunderboltOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import {
  applyDockerMirrorPanel,
  getDockerMirrorSources,
  refreshDockerMirrorSources,
} from "@/api/docker_daemon";
import type {
  DockerMirrorSource,
  DockerMirrorSourcesView,
} from "@/types/docker/response";
import { reportError } from "@/utils/error";
import SystemMirrorModal from "./SystemMirrorModal";

export default function MirrorSourcesCard({
  onApplied,
}: {
  /** 应用系统加速后回调（供 ConfigTab 刷新 daemon 配置） */
  onApplied?: () => void;
}) {
  const { message, modal } = App.useApp();
  const [view, setView] = useState<DockerMirrorSourcesView | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [selected, setSelected] = useState<React.Key[]>([]);
  /** 待应用的系统加速地址（非空时弹确认窗） */
  const [systemTargets, setSystemTargets] = useState<string[] | null>(null);

  const load = async () => {
    setLoading(true);
    try {
      setView(await getDockerMirrorSources());
    } catch (e) {
      reportError(e, "读取镜像加速源");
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
      setView((prev) => (prev ? { ...prev, items: res.items, fetched_at: res.fetched_at } : prev));
      message.success("镜像加速源已刷新");
    } catch (e) {
      reportError(e, "刷新镜像加速源");
    } finally {
      setRefreshing(false);
    }
  };

  /** 可选源：上游允许选用且最近检测在线（login 源需要登录态，不提供一键应用） */
  const usable = (row: DockerMirrorSource) => row.selectable && row.status === "online" && row.access !== "login";

  const applyPanel = async (url: string) => {
    modal.confirm({
      title: "设为面板加速",
      content: `面板发起的镜像拉取将自动拼接 ${url}（立即生效，无需重启 Docker）。`,
      okText: "应用",
      onOk: async () => {
        try {
          await applyDockerMirrorPanel(url);
          message.success("面板加速已生效");
          await load();
        } catch (e) {
          reportError(e, "应用面板加速");
        }
      },
    });
  };

  const clearPanel = async () => {
    modal.confirm({
      title: "清除面板加速",
      content: "面板发起的镜像拉取将恢复直连 Docker Hub（立即生效）。",
      okText: "清除",
      onOk: async () => {
        try {
          await applyDockerMirrorPanel("");
          message.success("已清除面板加速");
          await load();
        } catch (e) {
          reportError(e, "清除面板加速");
        }
      },
    });
  };

  const clearSystem = () => {
    modal.confirm({
      title: "清除系统加速",
      content: "将移除 daemon.json 的 registry-mirrors 并重启 Docker 生效。",
      okText: "清除",
      onOk: () => setSystemTargets([]),
    });
  };

  const columns: ColumnsType<DockerMirrorSource> = [
    {
      title: "名称",
      dataIndex: "name",
      render: (_, row) => (
        <Space size={4}>
          <span>{row.name}</span>
          {row.official && <Tag color="blue">官方</Tag>}
        </Space>
      ),
    },
    { title: "地址", dataIndex: "url", render: (v: string) => <Typography.Text copyable>{v}</Typography.Text> },
    {
      title: "标签",
      dataIndex: "tags",
      render: (tags: DockerMirrorSource["tags"]) => (
        <Space size={4} wrap>
          {tags.map((t) => (
            <Tag key={t.name} color={t.color || undefined}>
              {t.name}
            </Tag>
          ))}
        </Space>
      ),
    },
    {
      title: "状态",
      dataIndex: "status",
      render: (v: string, row) => (
        <Space size={4}>
          <Tag color={v === "online" ? "green" : "red"}>{v === "online" ? "在线" : "离线"}</Tag>
          {row.access === "login" && <Tag color="orange">需登录</Tag>}
          {row.access === "private" && <Tag>内网</Tag>}
        </Space>
      ),
    },
    {
      title: "操作",
      key: "action",
      render: (_, row) => (
        <Button
          size="small"
          type="link"
          icon={<ThunderboltOutlined />}
          disabled={!usable(row)}
          onClick={() => void applyPanel(row.url)}
        >
          面板加速
        </Button>
      ),
    },
  ];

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
          <Button size="small" icon={<ReloadOutlined />} loading={refreshing} onClick={() => void handleRefresh()}>
            刷新
          </Button>
        </Space>
      }
    >
      <Space direction="vertical" style={{ width: "100%" }} size={12}>
        <Space wrap>
          <span style={{ color: "rgba(0,0,0,0.45)" }}>面板加速：</span>
          {view?.panel_mirror ? (
            <>
              <Tag color="green">{view.panel_mirror}</Tag>
              <Button size="small" type="link" onClick={clearPanel}>
                清除
              </Button>
            </>
          ) : (
            <Tag>未启用（拉取直连）</Tag>
          )}
          <span style={{ color: "rgba(0,0,0,0.45)" }}>系统加速：</span>
          {view?.system_mirrors?.length ? (
            <>
              {view.system_mirrors.map((m) => (
                <Tag key={m} color="blue">
                  {m}
                </Tag>
              ))}
              <Button size="small" type="link" onClick={clearSystem}>
                清除
              </Button>
            </>
          ) : (
            <Tag>未配置（daemon.json 无 registry-mirrors）</Tag>
          )}
        </Space>

        <Table<DockerMirrorSource>
          size="small"
          rowKey="url"
          dataSource={view?.items ?? []}
          columns={columns}
          pagination={false}
          rowSelection={{
            selectedRowKeys: selected,
            onChange: setSelected,
            getCheckboxProps: (row) => ({ disabled: !usable(row) }),
          }}
        />

        <Space>
          <Button
            type="primary"
            icon={<ThunderboltOutlined />}
            disabled={selected.length === 0}
            onClick={() =>
              setSystemTargets(
                (view?.items ?? []).filter((r) => selected.includes(r.url)).map((r) => r.url),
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
