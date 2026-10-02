/**
 * 防火墙规则标签页：多维度筛选 + 新增 + 删除
 *
 * Docker 自动配置的规则（DOCKER 链 / docker 网桥 / 172.16~31.0.0/16 网段）
 * 强制过滤，不提供查看开关：这些规则由 Docker 随容器生命周期维护，
 * 混在访问规则里只有噪音。过滤条数在工具栏给出提示，便于确认规则确实存在。
 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { Card, Table, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { deleteFirewallRule, getFirewallRules } from "@/api/firewall";
import type { FirewallRule } from "@/types/firewall/response";
import { reportError } from "@/utils/error";
import RuleFormModal from "./RuleFormModal";
import RulesCheckPanel from "./RulesCheckPanel";
import RulesToolbar, { type RuleFilterValues } from "./RulesToolbar";
import { buildRuleColumns } from "./RulesColumns";
import "./firewall.css";

/** 筛选条件初值（全部为空 = 不过滤） */
const EMPTY_FILTERS: RuleFilterValues = {
  direction: "",
  action: "",
  protocol: "",
  port: "",
  source: "",
  keyword: "",
};

/** Docker 规则识别：DOCKER 链 / 跳转目标、docker 网桥接口、Docker 默认网段（172.16~31.0.0/16） */
export function isDockerRule(rule: FirewallRule): boolean {
  const zone = rule.zone?.toLowerCase() ?? "";
  const target = rule.target?.toLowerCase() ?? "";
  const raw = rule.raw?.toLowerCase() ?? "";
  if (zone.includes("docker")) return true;
  if (target.includes("docker")) return true;
  if (raw.includes("docker0") || raw.includes("docker_gwbridge")) return true;
  // Docker 默认网桥 172.17.0.0/16 及自定义网桥所在网段（MASQUERADE / ACCEPT 兜底）
  if (/172\.(1[6-9]|2[0-9]|3[01])\.0\.0\/16/.test(raw)) return true;
  return false;
}

interface Props {
  backend: string; /** 防火墙后端实现标识（必填） */
  /** 当前实现是否可管理规则 */
  disabled?: boolean;
}

export default function RulesTab({ backend, disabled }: Props) {
  const [rows, setRows] = useState<FirewallRule[]>([]);
  const [loading, setLoading] = useState(false);
  const [filters, setFilters] = useState<RuleFilterValues>(EMPTY_FILTERS);
  const [formOpen, setFormOpen] = useState(false);
  const [checkOpen, setCheckOpen] = useState(false);

  const load = useCallback(
    async (query: RuleFilterValues) => {
      if (disabled) {
        setRows([]);
        return;
      }
      setLoading(true);
      try {
        const res = await getFirewallRules({
          backend,
          direction: query.direction || undefined,
          action: query.action || undefined,
          protocol: query.protocol || undefined,
          port: query.port.trim() || undefined,
          source: query.source.trim() || undefined,
          keyword: query.keyword.trim() || undefined,
        });
        setRows(res.list || []);
      } catch (err) {
        message.error(reportError(err, "加载防火墙规则失败"));
      } finally {
        setLoading(false);
      }
    },
    [backend, disabled],
  );

  // 切换后端 / 权限变化时重置筛选并重新加载
  useEffect(() => {
    setFilters(EMPTY_FILTERS);
    load(EMPTY_FILTERS);
  }, [backend, disabled, load]);

  /** 更新筛选条件；query=true 时立即按新条件查询 */
  const changeFilters = (patch: Partial<RuleFilterValues>, query = true) => {
    const next = { ...filters, ...patch };
    setFilters(next);
    if (query) {
      load(next);
    }
  };

  const handleDelete = async (rule: FirewallRule) => {
    try {
      await deleteFirewallRule(rule);
      message.success("规则已删除");
      load(filters);
    } catch (err) {
      message.error(reportError(err, "删除规则失败"));
    }
  };

  const columns: ColumnsType<FirewallRule> = buildRuleColumns(handleDelete);

  // Docker 规则强制过滤：只统计条数用于提示，不提供展示入口
  const dockerFiltered = useMemo(
    () => rows.filter((r) => isDockerRule(r)).length,
    [rows],
  );
  const visibleRows = useMemo(
    () => rows.filter((r) => !isDockerRule(r)),
    [rows],
  );

  return (
    <div>
      <RulesToolbar
        value={filters}
        onChange={changeFilters}
        onQuery={() => load(filters)}
        dockerFiltered={dockerFiltered}
        checkOpen={checkOpen}
        onToggleCheck={() => setCheckOpen(!checkOpen)}
        onCreate={() => setFormOpen(true)}
        disabled={disabled}
      />
      {checkOpen && !disabled && (
        <Card size="small" className="fw-check-card">
          <RulesCheckPanel backend={backend} disabled={disabled} />
        </Card>
      )}
      <Table<FirewallRule>
        rowKey={(record) => record.id || record.raw}
        loading={loading}
        columns={columns}
        dataSource={visibleRows}
        pagination={false}
        scroll={{ x: 1220 }}
        locale={{
          emptyText: disabled
            ? "当前防火墙实现不支持规则管理"
            : dockerFiltered > 0
              ? `当前筛选条件下暂无规则（已过滤 ${dockerFiltered} 条 Docker 自动规则）`
              : "暂无规则（主机上未配置访问控制规则）",
        }}
      />
      <RuleFormModal
        open={formOpen}
        backend={backend}
        onCancel={() => setFormOpen(false)}
        onSuccess={() => {
          setFormOpen(false);
          load(filters);
        }}
      />
    </div>
  );
}
