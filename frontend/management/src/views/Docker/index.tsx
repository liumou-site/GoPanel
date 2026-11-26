/** Docker 管理页：概览 / 容器 / 编排 / 镜像 / 镜像仓库 / 镜像加速 / 网络 / 卷 / 配置 */
import { Alert, Space, Tag, Tabs, Tooltip } from "antd";
import { useSearchParams } from "react-router-dom";
import { useEffect, useState } from "react";
import PageTitle from "@/components/PageTitle";
import OverviewTab from "./OverviewTab";
import ComposeTab from "./ComposeTab";
import ConfigTab from "./ConfigTab";
import ContainersTab from "./ContainersTab";
import ImagesTab from "./ImagesTab";
import NetworkTab from "./NetworkTab";
import VolumeTab from "./VolumeTab";
import RegistryTab from "./RegistryTab";
import MirrorSourcesTab from "./MirrorSourcesTab";
import KiriConfigTab from "./KiriConfigTab";
import { getImageMirror } from "@/api/image_mirror";
import { getDockerRuntime } from "@/api/container_engine";
import type { DockerRuntimeState } from "@/types/manager/settings/container_engine";
import "./docker.css";

/** 标签页键（用于校验 URL 的 tab 参数，非法值回退概览） */
const TAB_KEYS = [
  "overview",
  "containers",
  "compose",
  "images",
  "registry",
  "mirror",
  "network",
  "volume",
  "config",
  "kiri-config",
];

export default function ManagerDocker() {
  // 首页资源卡片用 ?tab=containers / ?tab=images 直达对应标签页
  const [params, setParams] = useSearchParams();
  /** 当前面板加速源（主机[:端口]，空表示未启用），用于「镜像加速」标签标题上的绿色小标签 */
  const [panelMirror, setPanelMirror] = useState("");
  /** 当前引擎状态；读取失败按 Docker 兼容处理，不阻塞页面 */
  const [runtime, setRuntime] = useState<DockerRuntimeState | null>(null);
  const kiri = runtime?.kind === "kiri";
  const dockerOnly = !kiri;

  const raw = params.get("tab") || "overview";
  // 旧链接 ?tab=nv 归一化到网络页；引擎专属配置 Tab 只在对应引擎下出现
  const requested = TAB_KEYS.includes(raw)
    ? raw
    : raw === "nv"
      ? "network"
      : "overview";
  const activeKey =
    kiri && requested === "config"
      ? "kiri-config"
      : !kiri && requested === "kiri-config"
        ? "overview"
        : requested;

  // 标签标题与引擎状态只是辅助信息：读取失败静默降级，不在首屏弹错
  useEffect(() => {
    getImageMirror()
      .then((d) => setPanelMirror(d.mirror || ""))
      .catch(() => setPanelMirror(""));
    getDockerRuntime()
      .then(setRuntime)
      .catch(() => setRuntime(null));
  }, []);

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
        extra={
          <Tooltip title={runtime?.endpoint || "引擎状态未知"}>
            <Tag
              color={
                runtime?.reachable === false ? "error" : kiri ? "blue" : "green"
              }
            >
              {kiri ? "Kiri" : "Docker"}
              {runtime?.reachable === false ? " · 未连接" : ""}
            </Tag>
          </Tooltip>
        }
      />
      {kiri ? (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message="当前纳管 Kiri 容器引擎"
          description="容器、镜像、网络与卷照常管理；镜像源与不安全仓库请在「配置」Tab 内修改，保存后自动热加载，无需手写配置文件。"
        />
      ) : null}
      <Tabs
        activeKey={activeKey}
        onChange={changeTab}
        items={[
          { key: "overview", label: "概览", children: <OverviewTab /> },
          { key: "containers", label: "容器", children: <ContainersTab /> },
          { key: "compose", label: "编排", children: <ComposeTab /> },
          { key: "images", label: "镜像", children: <ImagesTab /> },
          { key: "registry", label: "镜像仓库", children: <RegistryTab /> },
          {
            key: "mirror",
            label: (
              <Space size={6}>
                镜像加速
                {panelMirror ? (
                  <Tooltip title="当前面板加速源（面板拉取自动拼接，立即生效）">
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
          { key: "network", label: "网络", children: <NetworkTab /> },
          { key: "volume", label: "卷", children: <VolumeTab /> },
          ...(kiri
            ? [
                {
                  key: "kiri-config",
                  label: "配置",
                  children: <KiriConfigTab />,
                },
              ]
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
