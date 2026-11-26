/** 系统设置 — Tab 容器（设置组按需扩展） */
import { Tabs } from "antd";
import AccessTab from "./AccessTab";
import ApiKeyTab from "./ApiKeyTab";
import ContainerEngineTab from "./ContainerEngineTab";
import GithubAccelTab from "./GithubAccelTab";
import DataShareTab from "./DataShareTab";
import DnsTab from "./DnsTab";
import HostsTab from "./HostsTab";
import ImageMirrorTab from "./ImageMirrorTab";
import LoginBgTab from "./LoginBgTab";
import LogExportTab from "./LogExportTab";
import ProxyTab from "./ProxyTab";
import ServiceTab from "./ServiceTab";
import SystemTab from "./SystemTab";
import TlsTab from "./TlsTab";
import TransferTab from "./TransferTab";

export default function SettingsTabs() {
  return (
    <Tabs
      items={[
        { key: "access", label: "访问地址", children: <AccessTab /> },
        { key: "system", label: "主机与时间", children: <SystemTab /> },
        { key: "tls", label: "HTTPS 证书", children: <TlsTab /> },
        { key: "datashare", label: "数据共享", children: <DataShareTab /> },
        { key: "dns", label: "自定义 DNS", children: <DnsTab /> },
        { key: "hosts", label: "Hosts 解析", children: <HostsTab /> },
        { key: "image-mirror", label: "镜像站", children: <ImageMirrorTab /> },
        {
          key: "container-engine",
          label: "容器引擎",
          children: <ContainerEngineTab />,
        },
        {
          key: "github-accel",
          label: "GitHub 加速",
          children: <GithubAccelTab />,
        },
        { key: "proxy", label: "代理地址", children: <ProxyTab /> },
        { key: "login-bg", label: "登录背景", children: <LoginBgTab /> },
        { key: "apikey", label: "API 密钥", children: <ApiKeyTab /> },
        { key: "transfer", label: "配置导入导出", children: <TransferTab /> },
        { key: "log-export", label: "运行日志", children: <LogExportTab /> },
        { key: "service", label: "服务管理", children: <ServiceTab /> },
      ]}
    />
  );
}
