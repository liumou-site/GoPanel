/** Docker 管理页：概览 / 容器 / 编排 / 镜像 / 镜像仓库 / 网络与卷 / 配置 */
import { Tabs } from "antd";
import { useSearchParams } from "react-router-dom";
import PageTitle from "@/components/PageTitle";
import OverviewTab from "./OverviewTab";
import ComposeTab from "./ComposeTab";
import ConfigTab from "./ConfigTab";
import ContainersTab from "./ContainersTab";
import ImagesTab from "./ImagesTab";
import InfraTab from "./InfraTab";
import RegistryTab from "./RegistryTab";
import "./docker.css";

/** 标签页键（用于校验 URL 的 tab 参数，非法值回退概览） */
const TAB_KEYS = [
  "overview",
  "containers",
  "compose",
  "images",
  "registry",
  "nv",
  "config",
];

export default function ManagerDocker() {
  // 首页资源卡片用 ?tab=containers / ?tab=images 直达对应标签页
  const [params, setParams] = useSearchParams();
  const raw = params.get("tab") || "overview";
  const activeKey = TAB_KEYS.includes(raw) ? raw : "overview";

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
          { key: "nv", label: "网络与卷", children: <InfraTab /> },
          { key: "config", label: "配置", children: <ConfigTab /> },
        ]}
      />
    </div>
  );
}
