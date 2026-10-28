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
  Alert,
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
  LinkOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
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
import buildMirrorColumns, { usableMirrorSource } from "./MirrorSourcesColumns";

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
  /** 接口级失败原文（后端连原始响应都没给出时才有值） */
  const [ifaceError, setIfaceError] = useState("");
  /** 待应用的系统加速地址（非空时弹确认窗） */
  const [systemTargets, setSystemTargets] = useState<string[] | null>(null);

  const load = async () => {
    setLoading(true);
    try {
      setView(await getDockerMirrorSources());
      setIfaceError("");
    } catch (e) {
      // 接口本身失败（面板请求出错 / 后端没返回原始响应）也要把原文留在页面上，
      // 不能只弹一个 3 秒就消失的 toast
      setView(null);
      setIfaceError(reportError(e, "读取镜像加速源"));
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

  const columns = buildMirrorColumns((url) => void applyPanel(url));

  /**
   * 上游原始响应区：成功失败都展示，不替用户归纳「成功 / 失败」。
   *
   * 后端把 raw_response / raw_error 原样带回来，这里只负责排版展示 ——
   * 用户要能自己看到上游到底回了什么（结构变了？HTML 错误页？限流？）。
   */
  const rawBlock = (
    <div>
      <Space wrap size={8} style={{ marginBottom: 6 }}>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          上游原始响应
        </Typography.Text>
        {view?.upstream_url ? (
          <Typography.Text code style={{ fontSize: 12 }}>
            GET {view.upstream_url}
          </Typography.Text>
        ) : null}
        {view?.upstream_status ? <Tag>HTTP {view.upstream_status}</Tag> : null}
        {view?.from_cache ? <Tag color="orange">取自缓存</Tag> : null}
      </Space>
      {ifaceError ? (
        <Alert
          type="error"
          showIcon
          message="面板接口返回的原始错误"
          description={<pre className="mirror-raw-pre">{ifaceError}</pre>}
        />
      ) : null}
      {view?.raw_error ? (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 8 }}
          message="上游返回的原始错误"
          description={<pre className="mirror-raw-pre">{view.raw_error}</pre>}
        />
      ) : null}
      {view?.raw_response ? (
        <pre className="mirror-raw-pre">{view.raw_response}</pre>
      ) : (
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          （本次没有拿到上游响应正文）
        </Typography.Text>
      )}
    </div>
  );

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
          <Button
            size="small"
            icon={<ReloadOutlined />}
            loading={refreshing}
            onClick={() => void handleRefresh()}
          >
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
            getCheckboxProps: (row) => ({ disabled: !usableMirrorSource(row) }),
          }}
        />

        {rawBlock}

        <Space>
          <Button
            type="primary"
            icon={<ThunderboltOutlined />}
            disabled={selected.length === 0}
            onClick={() =>
              setSystemTargets(
                (view?.items ?? [])
                  .filter((r) => selected.includes(r.url))
                  .map((r) => r.url),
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
