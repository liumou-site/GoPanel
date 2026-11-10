/** Docker 管理页：概览 / 容器 / 编排 / 镜像 / 镜像仓库 / 镜像加速 / 网络 / 卷 / 配置 */
import { Space, Tag, Tabs, Tooltip } from "antd";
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
import { getImageMirror } from "@/api/image_mirror";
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
];

export default function ManagerDocker() {
  // 首页资源卡片用 ?tab=containers / ?tab=images 直达对应标签页
  const [params, setParams] = useSearchParams();
  const raw = params.get("tab") || "overview";
  // 旧链接 ?tab=nv（网络与卷合并的标签页）归一化到网络页，避免收藏夹失效
  const activeKey = TAB_KEYS.includes(raw)
    ? raw
    : raw === "nv"
      ? "network"
      : "overview";

  /** 当前面板加速源（主机[:端口]，空表示未启用），用于「镜像加速」标签标题上的绿色小标签 */
  const [panelMirror, setPanelMirror] = useState("");

  // 标签标题只是辅助信息：读取失败静默降级，不在 Docker 页首屏弹错
  useEffect(() => {
    getImageMirror()
      .then((d) => setPanelMirror(d.mirror || ""))
      .catch(() => setPanelMirror(""));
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
      <PageTitle title="Docker 管理" />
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
            children: <MirrorSourcesTab onPanelMirrorChange={setPanelMirror} />,
          },
          { key: "network", label: "网络", children: <NetworkTab /> },
          { key: "volume", label: "卷", children: <VolumeTab /> },
          { key: "config", label: "配置", children: <ConfigTab /> },
        ]}
      />
    </div>
  );
}
