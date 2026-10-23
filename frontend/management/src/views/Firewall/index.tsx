/**
 * 操作系统防火墙管理
 *
 * 参考 1Panel 的防火墙模块：自动探测主机启用的防火墙实现
 * （firewalld / ufw / nftables / iptables），统一管理规则与启停。
 *
 * 面板以二进制形式直接运行在宿主机上（root），管理本机防火墙无需额外配置。
 *
 * 多节点：右上角切到具体节点时请求由拦截器自动反代到该节点；「综合视图」
 * 下列表汇总主节点（本机）与所有受管节点（可按节点筛选、按行操作），
 * 状态卡片仍只反映主节点（本机）。
 */
import { Alert, Card, Tabs } from "antd";
import PageTitle from "@/components/PageTitle";
import { useNode } from "@/context/NodeContext";
import { useFirewall } from "@/hooks/useFirewall";
import FirewallStatusCard from "./FirewallStatusCard";
import ForwardsTab from "./ForwardsTab";
import RulesTab from "./RulesTab";
import "./firewall.css";

export default function ManagerFirewall() {
  const firewall = useFirewall();
  const { nodes, isAll } = useNode();

  return (
    <div>
      <PageTitle title="防火墙管理" />
      {isAll && (
        <Alert
          type="info"
          showIcon
          className="fw-alert"
          message="当前为综合视图：访问规则与端口转发汇总主节点及所有受管节点"
          description="顶部状态卡片与转发引擎提示仅反映主节点（本机）；删除 / 启停按该行所属节点执行，新增在弹窗内选择目标节点"
        />
      )}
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
                  // 综合视图下本机权限不代表其他节点：交给各节点接口判断
                  disabled={!isAll && !firewall.manageable}
                  isAll={isAll}
                  nodes={nodes}
                />
              ),
            },
            {
              key: "forwards",
              label: "端口转发",
              children: <ForwardsTab isAll={isAll} nodes={nodes} />,
            },
          ]}
        />
      </Card>
    </div>
  );
}
