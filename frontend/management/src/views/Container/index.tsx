/** 容器管理页：概览 / 容器 / 编排 / 构建器 / 镜像 / 镜像仓库 / 镜像加速 / 网络 / 卷 / 引擎 / 配置 */
import { Space, Tag, Tabs, Tooltip } from "antd";
import { useSearchParams } from "react-router-dom";
import { useCallback, useEffect, useState } from "react";
import PageTitle from "@/components/PageTitle";
import ContainerEngineNotice from "./ContainerEngineNotice";
import OverviewTab from "./OverviewTab";
import ComposeTab from "./ComposeTab";
import BuildersTab from "./BuildersTab";
import ConfigTab from "./ConfigTab";
import ContainersTab from "./ContainersTab";
import ImagesTab from "./ImagesTab";
import LXCImagesTab from "./LXCImagesTab";
import LXCBindGroupsTab from "./LXCBindGroupsTab";
import NetworkTab from "./NetworkTab";
import LXCBridgePanel from "./LXCBridgePanel";
import VolumeTab from "./VolumeTab";
import RegistryTab from "./RegistryTab";
import MirrorSourcesTab from "./MirrorSourcesTab";
import KiriConfigTab from "./KiriConfigTab";
import EngineTab from "./EngineTab";
import { getImageMirror } from "@/api/image_mirror";
import { getDockerRuntime } from "@/api/container_engine";
import type { DockerRuntimeState } from "@/types/manager/settings/container_engine";
import "./container.css";

/** 标签页键（用于校验 URL 的 tab 参数，非法值回退概览） */
const TAB_KEYS = [
  "overview",
  "containers",
  "compose",
  "builders",
  "images",
  "lxc-images",
  "bind-groups",
  "registry",
  "mirror",
  "network",
  "volume",
  "engine",
  "config",
  "kiri-config",
];

export default function ManagerDocker() {
  // 首页资源卡片用 ?tab=containers / ?tab=images 直达对应标签页
  const [params, setParams] = useSearchParams();
  /** 当前面板加速镜像池（单站点地址 / 多站点数量，空表示暂无可用站点），用于「镜像加速」标签标题上的绿色小标签 */
  const [panelMirror, setPanelMirror] = useState("");
  /** 当前引擎状态；读取失败按 Docker 兼容处理，不阻塞页面 */
  const [runtime, setRuntime] = useState<DockerRuntimeState | null>(null);
  const kiri = runtime?.kind === "kiri";
  const podman = runtime?.kind === "podman";
  const nerdctl = runtime?.kind === "nerdctl";
  const lxc = runtime?.kind === "lxc";
  // 能力开关以服务端为准；旧后端没有这些字段时按 Docker 兼容处理。
  const imageEnabled = runtime ? runtime.image_management !== false : true;
  const networkEnabled = runtime ? runtime.network_management !== false : true;
  const volumeEnabled = runtime ? runtime.volume_management !== false : true;
  const composeEnabled = runtime ? runtime.compose_management !== false : true;
  const canCreate = runtime ? runtime.container_create !== false : true;
  // LXC 不走 Docker 镜像语义：容器页的创建入口是「选镜像 → 预检 → lxc-create」
  const canCreateLXC = runtime ? runtime.lxc_container_create === true : false;
  const canExport = runtime ? runtime.container_export !== false : true;
  const canClean = runtime ? runtime.container_clean !== false : true;
  const builderEnabled = runtime ? runtime.builder_management !== false : true;
  // Docker 专属能力以服务端判定为准：Podman 之前被误当成 Docker 显示了
  // daemon.json / 安全重启入口，点进去才被后端拒绝。
  const dockerOnly = runtime ? runtime.docker_only_capabilities === true : true;
  /** 重新读取引擎状态；切换引擎后同步页头徽标与 Docker/Kiri 专属 Tab */
  const refreshRuntime = useCallback(() => {
    getDockerRuntime()
      .then(setRuntime)
      .catch(() => setRuntime(null));
  }, []);
  // 保存引擎设置后递增：容器/镜像 Tab 重新挂载，按新的默认显示引擎重新拉取。
  const [engineRevision, setEngineRevision] = useState(0);
  const handleEngineChange = useCallback(() => {
    setEngineRevision((value) => value + 1);
    refreshRuntime();
  }, [refreshRuntime]);
  /** 引擎展示名：类型 + 端点所属用户（rootless Podman / 用户态 Kiri 才有非 root 归属） */
  const engineLabel = kiri
    ? "Kiri"
    : podman
      ? "Podman"
      : nerdctl
        ? "nerdctl"
        : lxc
          ? "LXC"
          : "Docker";
  const ownerText =
    runtime?.owner && runtime.owner !== "root" ? ` · ${runtime.owner}` : "";

  const raw = params.get("tab") || "overview";
  // 旧链接 ?tab=nv 归一化到网络页；引擎专属配置 Tab 只在对应引擎下出现
  const requested = TAB_KEYS.includes(raw)
    ? raw
    : raw === "nv"
      ? "network"
      : "overview";
  // URL 里可能保留着旧引擎的 tab；当前引擎没有该能力时回到概览，避免空白页。
  const activeKey = (() => {
    if (kiri && requested === "config") return "kiri-config";
    if (!kiri && requested === "kiri-config") return "overview";
    if (lxc && requested === "config") return "overview";
    // LXC 没有 Docker 镜像语义，?tab=images 落在专属 LXC 镜像页。
    if (lxc && requested === "images") return "lxc-images";
    if (lxc && requested === "lxc-images") return "lxc-images";
    if (!lxc && requested === "lxc-images") return "overview";
    if (!lxc && requested === "bind-groups") return "overview";
    if (!composeEnabled && requested === "compose") return "overview";
    if (!builderEnabled && requested === "builders") return "overview";
    if (lxc && ["registry", "mirror"].includes(requested)) return "overview";
    if (!imageEnabled && ["images", "registry", "mirror"].includes(requested)) {
      return lxc && requested === "images" ? "lxc-images" : "overview";
    }
    if (!networkEnabled && requested === "network") return "overview";
    if (!volumeEnabled && requested === "volume") return "overview";
    return requested;
  })();

  // 标签标题与引擎状态只是辅助信息：读取失败静默降级，不在首屏弹错
  useEffect(() => {
    getImageMirror()
      .then((d) => {
        const pool = d.mirrors?.filter(Boolean) ?? [];
        setPanelMirror(
          pool.length > 1 ? `${pool.length} 个站点` : (pool[0] ?? ""),
        );
      })
      .catch(() => setPanelMirror(""));
    refreshRuntime();
  }, [refreshRuntime]);

  /** 切换标签页并同步到 URL（概览为默认值，不写参数） */
  const changeTab = (key: string) => {
    const next = new URLSearchParams(params);
    if (key === "overview") {
      next.delete("tab");
    } else {
      next.set("tab", key);
    }
    setParams(next, { replace: true });
  };

  return (
    <div>
      <PageTitle
        title="容器管理"
        notice={
          kiri || podman || nerdctl || lxc ? (
            <ContainerEngineNotice runtime={runtime} label={engineLabel} />
          ) : null
        }
        extra={
          <Tooltip title={runtime?.endpoint || "引擎状态未知"}>
            <Tag
              color={
                runtime?.reachable === false ? "error" : kiri ? "blue" : "green"
              }
            >
              {engineLabel}
              {ownerText}
              {runtime?.reachable === false ? " · 未连接" : ""}
            </Tag>
          </Tooltip>
        }
      />
      <Tabs
        activeKey={activeKey}
        onChange={changeTab}
        items={[
          {
            key: "overview",
            label: "概览",
            children: <OverviewTab engine={runtime?.kind} />,
          },
          {
            key: "containers",
            label: "容器",
            children: (
              <ContainersTab
                key={`containers-${engineRevision}`}
                canCreate={canCreate}
                canCreateLXC={canCreateLXC}
                canExport={canExport}
                canClean={canClean}
                defaultEngine={runtime?.kind || ""}
                onGoImages={() => changeTab("lxc-images")}
              />
            ),
          },
          ...(composeEnabled
            ? [{ key: "compose", label: "编排", children: <ComposeTab /> }]
            : []),
          ...(builderEnabled
            ? [
                {
                  key: "builders",
                  label: "构建器",
                  children: <BuildersTab key={`builders-${engineRevision}`} />,
                },
              ]
            : []),
          ...(imageEnabled
            ? [
                {
                  key: "images",
                  label: "镜像",
                  children: (
                    <ImagesTab
                      key={`images-${engineRevision}`}
                      defaultEngine={runtime?.kind || ""}
                    />
                  ),
                },
                {
                  key: "registry",
                  label: "镜像仓库",
                  children: <RegistryTab />,
                },
                {
                  key: "mirror",
                  label: (
                    <Space size={6}>
                      镜像加速
                      {panelMirror ? (
                        <Tooltip title="当前面板加速镜像池（面板拉取按并行竞速 / 串行兜底自动拼接，立即生效）">
                          <Tag color="green" style={{ marginInlineEnd: 0 }}>
                            {panelMirror}
                          </Tag>
                        </Tooltip>
                      ) : null}
                    </Space>
                  ),
                  children: (
                    <MirrorSourcesTab
                      onPanelMirrorChange={setPanelMirror}
                      dockerOnly={dockerOnly}
                    />
                  ),
                },
              ]
            : []),
          ...(lxc
            ? [
                {
                  key: "lxc-images",
                  label: "镜像",
                  children: <LXCImagesTab />,
                },
                {
                  key: "bind-groups",
                  label: "绑定组",
                  children: <LXCBindGroupsTab />,
                },
              ]
            : []),
          ...(networkEnabled
            ? [
                {
                  key: "network",
                  label: "网络",
                  // LXC 的“网络”是宿主机桥接口，只读视图；Docker 系才是引擎内网络对象。
                  children: lxc ? <LXCBridgePanel /> : <NetworkTab />,
                },
              ]
            : []),
          ...(volumeEnabled
            ? [{ key: "volume", label: "卷", children: <VolumeTab /> }]
            : []),
          {
            key: "engine",
            label: "引擎",
            children: <EngineTab onEngineChange={handleEngineChange} />,
          },
          ...(kiri
            ? [
                {
                  key: "kiri-config",
                  label: "配置",
                  children: <KiriConfigTab />,
                },
              ]
            : lxc
              ? []
              : [
                  {
                    key: "config",
                    label: "配置",
                    children: <ConfigTab dockerOnly={dockerOnly} />,
                  },
                ]),
        ]}
      />
    </div>
  );
}
