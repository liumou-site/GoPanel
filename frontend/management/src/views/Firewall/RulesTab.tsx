/**
 * 防火墙规则标签页：分页列表 + 多维度筛选 + 新增 + 删除
 *
 * Docker 自动配置的规则（DOCKER 链 / docker 网桥 / 172.16~31.0.0/16 网段）
 * 由接口在分页前剔除（exclude_docker），过滤条数随响应返回：这样「当前页条数 /
 * 总数 / 已过滤条数」口径一致，不会出现每页被 Docker 规则占掉名额的情况。
 *
 * 综合视图（全部节点）下列表汇总本机与各受管节点，删除按行所属节点执行；
 * 新增在弹窗里选择目标节点。
 */
import { useState } from "react";
import { Alert, Card, Table } from "antd";
import type { ColumnsType } from "antd/es/table";
import { useFirewallRules } from "@/hooks/useFirewallRules";
import type { FirewallRule } from "@/types/firewall/response";
import RuleFormModal from "./RuleFormModal";
import RulesCheckPanel from "./RulesCheckPanel";
import RulesToolbar from "./RulesToolbar";
import { buildRuleColumns } from "./RulesColumns";
import "./firewall.css";

interface Props {
  backend: string; /** 防火墙后端实现标识（单节点模式下的当前实现） */
  /** 当前实现是否可管理规则（单节点模式生效；综合视图按节点各自判断） */
  disabled?: boolean;
  /** 是否综合视图（全部节点） */
  isAll?: boolean;
  /** 可选受管节点（综合视图节点筛选用） */
  nodes?: { uuid: string; name: string }[];
}

export default function RulesTab({ backend, disabled, isAll, nodes }: Props) {
  const rules = useFirewallRules({ backend, disabled });
  const [formOpen, setFormOpen] = useState(false);
  const [checkOpen, setCheckOpen] = useState(false);

  const columns: ColumnsType<FirewallRule> = buildRuleColumns({
    onDelete: (rule) => void rules.remove(rule),
    showNode: isAll,
  });

  // 综合视图：体检针对某个具体节点（按当前节点筛选值），未筛到节点时无处执行
  const checkNode = isAll ? rules.nodeFilter : undefined;
  const nodePicked = !isAll || checkNode !== undefined;
  const showCheck = checkOpen && !disabled && nodePicked;

  return (
    <div>
      <RulesToolbar
        value={rules.filters}
        onChange={rules.changeFilters}
        onQuery={rules.search}
        dockerFiltered={rules.dockerFiltered}
        checkOpen={checkOpen && nodePicked}
        onToggleCheck={() => setCheckOpen(!checkOpen)}
        onCreate={() => setFormOpen(true)}
        disabled={disabled}
        isAll={isAll}
        nodes={nodes}
        nodeFilter={rules.nodeFilter}
        onNodeFilterChange={rules.changeNodeFilter}
      />
      {isAll && rules.failedNodes > 0 && (
        <Alert
          className="fw-check-alert"
          showIcon
          type="warning"
          message={`有 ${rules.failedNodes} 个节点的规则拉取失败`}
          description="失败节点多为未启用防火墙或未安装对应实现，其规则未纳入本次汇总"
        />
      )}
      {showCheck && (
        <Card size="small" className="fw-check-card">
          <RulesCheckPanel
            key={checkNode ?? "local"}
            backend={backend}
            nodeUuid={checkNode}
            disabled={disabled}
          />
        </Card>
      )}
      <Table<FirewallRule>
        rowKey={(record) =>
          `${record.node_uuid || ""}|${record.id || record.raw}`
        }
        loading={rules.loading}
        columns={columns}
        dataSource={rules.rows}
        pagination={{
          current: rules.page,
          pageSize: rules.pageSize,
          total: rules.total,
          showSizeChanger: true,
          showTotal: (t) => `共 ${t} 条`,
          onChange: rules.changePage,
        }}
        scroll={{ x: isAll ? 1350 : 1220 }}
        locale={{
          emptyText: disabled
            ? "当前防火墙实现不支持规则管理"
            : "当前筛选条件下暂无规则（主机上未配置访问控制规则）",
        }}
      />
      <RuleFormModal
        open={formOpen}
        backend={backend}
        isAll={isAll}
        nodes={nodes}
        defaultNode={rules.nodeFilter}
        onCancel={() => setFormOpen(false)}
        onSuccess={() => {
          setFormOpen(false);
          void rules.reload();
        }}
      />
    </div>
  );
}
