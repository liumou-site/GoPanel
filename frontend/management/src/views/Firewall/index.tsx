/**
 * 操作系统防火墙管理
 *
 * 参考 1Panel 的防火墙模块：自动探测主机启用的防火墙实现
 * （firewalld / ufw / nftables / iptables），统一管理规则与启停。
 *
 * 面板以二进制形式直接运行在宿主机上（root），管理本机防火墙无需额外配置。
 */
import { Alert, Card, Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import { useFirewall } from "@/hooks/useFirewall";
import FirewallStatusCard from "./FirewallStatusCard";
import ForwardsTab from "./ForwardsTab";
import RulesTab from "./RulesTab";
import "./firewall.css";

export default function ManagerFirewall() {
  const firewall = useFirewall();

  return (
    <div>
      <PageTitle title="防火墙管理" />
      {firewall.env?.hint && (
        <Alert
          type="info"
          showIcon
          className="fw-alert"
          message={firewall.env.hint}
        />
      )}
      {firewall.permission && !firewall.permission.can_write && (
        <Alert
          type="warning"
          showIcon
          className="fw-alert"
          message="权限不足，防火墙命令不会被执行"
          description={
            <>
              {firewall.permission.reason}
              {firewall.permission.hint
                ? `（${firewall.permission.hint}）`
                : ""}
            </>
          }
        />
      )}
      <FirewallStatusCard
        status={firewall.status}
        env={firewall.env}
        permission={firewall.permission}
        loading={firewall.loading}
        acting={firewall.acting}
        manageable={firewall.manageable}
        onReload={firewall.load}
        onAct={firewall.act}
      />
      <Card size="small" className="fw-rules-card">
        <Tabs
          defaultActiveKey="rules"
          items={[
            {
              key: "rules",
              label: "访问规则",
              children: (
                <RulesTab
                  backend={firewall.backend}
                  disabled={!firewall.manageable}
                />
              ),
            },
            { key: "forwards", label: "端口转发", children: <ForwardsTab /> },
          ]}
        />
      </Card>
    </div>
  );
}
