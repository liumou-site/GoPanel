/**
 * WAF 管理（Coraza 引擎 + coraza-nginx 连接器）
 *
 * 全局 + 站点级两层防护：全局设置（开关/模式/CRS/审计）、自定义规则
 * （SecLang）、站点级开关与模式覆盖、审计日志解析展示。
 * 引擎安装与规则集下载均在本页发起（Linux 原生 nginx/openresty）。
 */
import { Card, Col, Row, Statistic, Tabs, Tag } from "antd";
import PageTitle from "@/components/PageTitle";
import { useWaf } from "@/hooks/useWaf";
import LogsTab from "./LogsTab";
import RulesTab from "./RulesTab";
import SettingsTab from "./SettingsTab";
import SitesTab from "./SitesTab";

export default function ManagerWaf() {
  const waf = useWaf();
  const st = waf.status;

  return (
    <div>
      <PageTitle title="WAF 管理" />
      <Row gutter={12} style={{ marginBottom: 12 }}>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="WAF 引擎"
              value={st?.engine_installed ? "已安装" : "未安装"}
              styles={{ content: { fontSize: 18 } }}
              prefix={
                st?.engine_installed ? (
                  <Tag color="green">coraza-nginx</Tag>
                ) : (
                  <Tag color="default">未安装</Tag>
                )
              }
            />
            <div style={{ color: "var(--text-2)", fontSize: 12, marginTop: 4 }}>
              {st?.module_version || "需在设置页安装引擎"}
            </div>
          </Card>
        </Col>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="OWASP CRS"
              value={st?.crs_installed ? st.crs_version : "未安装"}
              styles={{ content: { fontSize: 18 } }}
              prefix={
                st?.crs_installed ? (
                  <Tag color="blue">规则集</Tag>
                ) : (
                  <Tag color="default">未安装</Tag>
                )
              }
            />
          </Card>
        </Col>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="自定义规则"
              value={st?.custom_rule_count ?? 0}
              styles={{ content: { fontSize: 18 } }}
              prefix={<Tag color="purple">SecLang</Tag>}
            />
          </Card>
        </Col>
        <Col span={6}>
          <Card size="small">
            <Statistic
              title="审计日志"
              value={st?.log_count ?? 0}
              styles={{ content: { fontSize: 18 } }}
              prefix={<Tag color="orange">文件</Tag>}
            />
          </Card>
        </Col>
      </Row>
      <Card size="small">
        <Tabs
          defaultActiveKey="settings"
          items={[
            {
              key: "settings",
              label: "全局设置",
              children: <SettingsTab waf={waf} />,
            },
            { key: "rules", label: "自定义规则", children: <RulesTab /> },
            { key: "sites", label: "站点级设置", children: <SitesTab /> },
            { key: "logs", label: "审计日志", children: <LogsTab /> },
          ]}
        />
      </Card>
    </div>
  );
}
