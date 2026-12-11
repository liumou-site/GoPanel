/**
 * 安装向导的引擎栏：显示当前容器引擎，Docker 应用只允许 Docker API 兼容引擎。
 *
 * Docker Compose 应用需要 Docker Engine API；LXC 是系统容器，选了它安装一定会
 * 失败，因此在预览与安装前就拦截，并允许在这里直接切到本机可用的兼容引擎。
 */
import { Alert, Button, Card, Select, Space, Tag, message } from "antd";
import { SwapOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  getContainerEngine,
  getDockerRuntime,
  saveContainerEngine,
} from "@/api/container_engine";
import type {
  ContainerEngineKind,
  ContainerEngineOverview,
  DockerRuntimeState,
} from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";

const KIND_LABELS: Record<ContainerEngineKind, string> = {
  docker: "Docker",
  kiri: "Kiri",
  podman: "Podman",
  nerdctl: "nerdctl",
  lxc: "LXC",
};

/** Docker Compose 应用可运行的引擎（LXC 不是 Docker API 兼容引擎）。 */
const DOCKER_COMPATIBLE: ContainerEngineKind[] = [
  "docker",
  "kiri",
  "podman",
  "nerdctl",
];

const kindLabel = (kind: string) =>
  KIND_LABELS[kind as ContainerEngineKind] || kind || "未知";

export default function InstallEngineBar({
  active,
  onBlockedChange,
  onEngineChange,
}: {
  /** 当前安装类型是否为 docker（binary 不依赖容器引擎） */
  active: boolean;
  /** 当前引擎不可用时通知向导禁用预览 / 安装按钮 */
  onBlockedChange: (blocked: boolean) => void;
  /** 当前引擎端点变化（加载 / 切换成功）时通知向导重新拉取依赖引擎的数据 */
  onEngineChange?: (engineKey: string) => void;
}) {
  const [runtime, setRuntime] = useState<DockerRuntimeState | null>(null);
  const [overview, setOverview] = useState<ContainerEngineOverview | null>(
    null,
  );
  const [loading, setLoading] = useState(false);
  const [switching, setSwitching] = useState(false);
  const [selected, setSelected] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [rt, ov] = await Promise.all([
        getDockerRuntime(),
        getContainerEngine(),
      ]);
      setRuntime(rt);
      setOverview(ov);
      const engineKey = `${rt.kind || ov.kind}|${rt.endpoint || ov.endpoint}`;
      setSelected(engineKey);
      onEngineChange?.(engineKey);
    } catch (err) {
      message.error(reportError(err, "读取当前容器引擎失败"));
    } finally {
      setLoading(false);
    }
  }, [onEngineChange]);

  useEffect(() => {
    if (active) void load();
  }, [active, load]);

  const currentKind = (runtime?.kind || overview?.kind || "") as
    ContainerEngineKind | "";
  const currentEndpoint = runtime?.endpoint || overview?.endpoint || "";
  const compatible = DOCKER_COMPATIBLE.includes(
    currentKind as ContainerEngineKind,
  );
  const blocked = active && (!currentKind || !compatible);
  useEffect(() => {
    onBlockedChange(blocked);
  }, [blocked, onBlockedChange]);

  const options = useMemo(() => {
    const seen = new Set<string>();
    const items: { value: string; label: string }[] = [];
    const push = (kind: ContainerEngineKind, endpoint: string) => {
      const key = `${kind}|${endpoint}`;
      if (seen.has(key)) return;
      seen.add(key);
      items.push({
        value: key,
        label: `${kindLabel(kind)} · ${endpoint}`,
      });
    };
    if (currentKind && compatible && currentEndpoint) {
      push(currentKind, currentEndpoint);
    }
    for (const candidate of overview?.engines || []) {
      if (
        DOCKER_COMPATIBLE.includes(candidate.kind) &&
        candidate.accessible &&
        !candidate.restricted_reason
      ) {
        push(candidate.kind, candidate.endpoint);
      }
    }
    return items;
  }, [compatible, currentEndpoint, currentKind, overview]);

  // 当前引擎不兼容时 selected 仍是 LXC（不在候选列表里），显示上回退到第一个
  // 兼容候选，避免用户误以为 LXC 是可选的安装引擎。
  const selectedValue = options.some((item) => item.value === selected)
    ? selected
    : options[0]?.value || "";
  // 已兼容且只有一个候选时没有可切换目标，隐藏下拉与切换按钮；当前引擎
  // 不兼容时即使只有一个候选也必须保留切换入口，否则用户无法继续安装。
  const showSwitcher = options.length > 1 || !compatible;

  const switchEngine = async () => {
    const [kind, endpoint] = selectedValue.split("|");
    if (!kind || !endpoint) {
      message.warning("请选择要切换的兼容引擎");
      return;
    }
    setSwitching(true);
    try {
      await saveContainerEngine({
        kind: kind as ContainerEngineKind,
        endpoint,
      });
      message.success(`已切换容器引擎：${kindLabel(kind)}`);
      await load();
    } catch (err) {
      message.error(reportError(err, "切换容器引擎失败"));
    } finally {
      setSwitching(false);
    }
  };

  if (!active) {
    return (
      <Card size="small" style={{ marginBottom: 16 }}>
        <Space>
          <Tag color="blue">二进制应用</Tag>
          <span>直接运行在宿主机 systemd 中，不依赖容器引擎</span>
        </Space>
      </Card>
    );
  }

  return (
    <Card
      size="small"
      loading={loading}
      style={{ marginBottom: 16 }}
      title="安装引擎"
      extra={
        <Space>
          <span>当前</span>
          <Tag color={compatible ? "green" : "red"}>
            {currentKind ? kindLabel(currentKind) : "未知"}
          </Tag>
        </Space>
      }
    >
      {blocked ? (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 12 }}
          title={
            currentKind
              ? `${kindLabel(currentKind)} 不支持 Docker 应用`
              : "尚未确定容器引擎"
          }
          description="Docker 应用通过 Compose 安装，只能使用 Docker / Kiri / Podman / nerdctl。请选择下方兼容引擎并切换后再继续。"
        />
      ) : (
        <Alert
          type="success"
          showIcon
          style={{ marginBottom: 12 }}
          title={`当前引擎 ${kindLabel(currentKind)} 兼容 Docker 应用`}
          description={currentEndpoint}
        />
      )}
      {showSwitcher ? (
        <Space.Compact style={{ width: "100%" }}>
          <Select
            style={{ flex: 1 }}
            value={selectedValue}
            onChange={setSelected}
            placeholder="选择兼容的容器引擎"
            options={options}
            notFoundContent="本机没有可用的兼容引擎候选"
          />
          <Button
            icon={<SwapOutlined />}
            loading={switching}
            disabled={!selectedValue || options.length === 0}
            onClick={() => void switchEngine()}
          >
            切换
          </Button>
        </Space.Compact>
      ) : null}
    </Card>
  );
}
