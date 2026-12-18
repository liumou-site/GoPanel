/** 安装向导第 2 步：选择容器网络（默认 = 引擎默认网络，binary / package 无此步）。 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Empty,
  Radio,
  Space,
  Tag,
  Typography,
} from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { getDockerNetworks } from "@/api/container";
import { getDockerRuntime } from "@/api/container_engine";
import type { DockerNetworkItem } from "@/types/container/response";
import type { DockerRuntimeState } from "@/types/manager/settings/container_engine";
import type { StoreNetworkInfo } from "@/types/store/options";
import { reportError } from "@/utils/error";
import InstallAppNetworkList from "./InstallAppNetworkList";

interface Props {
  value: string;
  onChange: (value: string) => void;
  /** 当前是否处于「选择网络」步骤：每次进入都重新拉取，不能沿用打开向导时的旧列表 */
  active: boolean;
  /** 安装引擎栏切换后的端点标识：变化时重新拉取当前引擎网络 */
  engineKey?: string;
  /** 网络列表加载状态：加载中禁止进入下一步，避免提交尚未校验的网络 */
  onLoadingChange?: (loading: boolean) => void;
  /** 应用作者声明的自定义网络：非空时只展示应用网络，不展示系统网络 */
  customNetworks?: StoreNetworkInfo[];
}

/** 内置网络不能作为 external 引用；同名网络只保留一条，避免同一网络重复展示。 */
function normalizeNetworks(rows: DockerNetworkItem[]): DockerNetworkItem[] {
  const seen = new Set<string>();
  const out: DockerNetworkItem[] = [];
  for (const item of rows) {
    const name = item.name.trim();
    if (!name || item.builtin) continue;
    const lower = name.toLowerCase();
    if (lower === "bridge" || lower === "host" || lower === "none") continue;
    if (seen.has(name)) continue;
    seen.add(name);
    out.push(item);
  }
  return out.sort((a, b) => a.name.localeCompare(b.name));
}

/**
 * 安装网络选择：默认项为引擎默认网络；其余选项全部来自当前引擎的实时网络
 * 列表（进入步骤 / 切换引擎 / 点刷新都会重新请求），不再内置任何“可能存在”
 * 的网络项，删除成功的网络不会继续显示。
 */
export default function InstallNetworkStep({
  value,
  onChange,
  active,
  engineKey,
  onLoadingChange,
  customNetworks,
}: Props) {
  const [rows, setRows] = useState<DockerNetworkItem[]>([]);
  const [runtime, setRuntime] = useState<DockerRuntimeState | null>(null);
  const [loading, setLoading] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const seqRef = useRef(0);
  const appNetworks = customNetworks ?? [];
  const customMode = appNetworks.length > 0;

  const load = useCallback(async () => {
    const seq = ++seqRef.current;
    setLoading(true);
    onLoadingChange?.(true);
    setLoaded(false);
    setError("");
    // 刷新期间不保留上一次的网络项：已删除的网络绝不能继续出现在可选项里。
    setRows([]);
    setRuntime(null);
    try {
      const rt = await getDockerRuntime();
      if (seq !== seqRef.current) return;
      setRuntime(rt);
      if (!rt.endpoint) {
        throw new Error("当前没有可用的容器引擎端点");
      }
      if (rt.reachable === false) {
        throw new Error(rt.message || "当前容器引擎不可达");
      }
      const list = await getDockerNetworks({ endpoint: rt.endpoint });
      if (seq !== seqRef.current) return;
      setRows(normalizeNetworks(list));
      setLoaded(true);
    } catch (err) {
      if (seq !== seqRef.current) return;
      setRows([]);
      // 读不到实际网络时无法校验已选值，回退默认网络，避免引用可能已删除的网络。
      onChange("");
      setError(reportError(err, "加载容器网络失败"));
    } finally {
      if (seq === seqRef.current) {
        setLoading(false);
        onLoadingChange?.(false);
      }
    }
  }, [onChange, onLoadingChange]);

  // 只在步骤可见时拉取：打开向导时不再预取，避免拿到切换引擎前的旧列表。
  // 应用注册了自定义网络时不读取系统网络列表，直接展示应用网络信息。
  useEffect(() => {
    if (!active) return;
    if (customMode) {
      setLoading(false);
      setRows([]);
      setError("");
      setLoaded(true);
      onLoadingChange?.(false);
      return;
    }
    void load();
  }, [active, engineKey, load, customMode, onLoadingChange]);

  // 刷新后选中的网络已不存在（例如刚在容器网络页删除）：回退到默认网络，
  // 防止带着不存在的网络进入编排与安装。应用自定义网络模式不使用系统选择值。
  useEffect(() => {
    if (!active || !loaded || !value || customMode) return;
    if (!rows.some((item) => item.name === value)) {
      onChange("");
    }
  }, [active, loaded, onChange, rows, value, customMode]);

  if (customMode) {
    return <InstallAppNetworkList networks={appNetworks} />;
  }

  const engineLabel = runtime?.kind
    ? `${runtime.kind} · ${runtime.endpoint}`
    : runtime?.endpoint || "读取中";

  return (
    <Card
      loading={loading && !loaded && rows.length === 0}
      title="容器网络"
      extra={
        <Button
          size="small"
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={() => void load()}
        >
          刷新
        </Button>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="选择容器网络"
        description="列表实时读取当前引擎的实际网络，以引擎当前状态为准；删除成功的网络不会继续显示。选择自定义网络时，编排将以 external 方式引用并接入全部服务。"
      />
      <Space size={8} wrap style={{ marginBottom: 16 }}>
        <Typography.Text type="secondary">当前引擎</Typography.Text>
        <Tag color="blue">{engineLabel}</Tag>
      </Space>
      {error ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          title="读取容器网络失败"
          description={error}
          action={
            <Button size="small" onClick={() => void load()}>
              重试
            </Button>
          }
        />
      ) : null}
      <Radio.Group
        value={value}
        onChange={(e) => onChange(e.target.value as string)}
        style={{ display: "grid", gap: 12 }}
      >
        <Radio value="">
          <Typography.Text strong>引擎默认网络</Typography.Text>
          <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
            使用引擎默认 bridge 与 compose 项目网络，最简单、兼容性最好
          </Typography.Paragraph>
        </Radio>
        {rows.map((item) => (
          <Radio key={`${item.endpoint ?? ""}::${item.name}`} value={item.name}>
            <Typography.Text strong>{item.name}</Typography.Text>
            <Typography.Text type="secondary">
              {" "}
              （{item.driver}
              {item.subnets?.length ? ` · ${item.subnets.join(" / ")}` : ""}
              {item.container_count > 0
                ? ` · ${item.container_count} 个容器`
                : ""}
              ）
            </Typography.Text>
            {item.name === "gopanel-net" ? (
              <Tag color="green" style={{ marginInlineStart: 8 }}>
                面板网络
              </Tag>
            ) : null}
          </Radio>
        ))}
      </Radio.Group>
      {!loading && !error && loaded && rows.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description="当前引擎没有可用的自定义网络；内置的 bridge / host / none 不能作为 external 网络引用"
          style={{ marginTop: 16 }}
        />
      ) : null}
    </Card>
  );
}
