/** Docker 管理页：概览 / 容器 / 编排 / 镜像 / 网络与卷 / 配置 */
import { Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import OverviewTab from "./OverviewTab";
import ComposeTab from "./ComposeTab";
import ConfigTab from "./ConfigTab";
import ContainersTab from "./ContainersTab";
import ImagesTab from "./ImagesTab";
import InfraTab from "./InfraTab";
import "./docker.css";

export default function ManagerDocker() {
  return (
    <div>
      <PageTitle title="Docker 管理" />
      <Tabs
        items={[
          { key: "overview", label: "概览", children: <OverviewTab /> },
          { key: "containers", label: "容器", children: <ContainersTab /> },
          { key: "compose", label: "编排", children: <ComposeTab /> },
          { key: "images", label: "镜像", children: <ImagesTab /> },
          { key: "nv", label: "网络与卷", children: <InfraTab /> },
          { key: "config", label: "配置", children: <ConfigTab /> },
        ]}
      />
    </div>
  );
}
