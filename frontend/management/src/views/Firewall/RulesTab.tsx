/** 防火墙规则标签页：筛选 + 隐藏 Docker 规则开关 + 新增 + 删除 */
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Button,
  Card,
  Input,
  Select,
  Space,
  Switch,
  Table,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
} from "@ant-design/icons";
import { deleteFirewallRule, getFirewallRules } from "@/api/firewall";
import type { FirewallRule } from "@/types/firewall/response";
import { reportError } from "@/utils/error";
import RuleFormModal from "./RuleFormModal";
import RulesCheckPanel from "./RulesCheckPanel";
import { buildRuleColumns } from "./RulesColumns";
import "./firewall.css";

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
  const [keyword, setKeyword] = useState("");
  const [direction, setDirection] = useState<string>("");
  const [hideDocker, setHideDocker] = useState(true);
  const [formOpen, setFormOpen] = useState(false);
  const [checkOpen, setCheckOpen] = useState(false);

  const load = useCallback(
    async (kw = keyword, dir = direction) => {
      if (disabled) {
        setRows([]);
        return;
      }
      setLoading(true);
      try {
        const res = await getFirewallRules({
          backend,
          keyword: kw || undefined,
          direction: dir || undefined,
        });
        setRows(res.list || []);
      } catch (err) {
        message.error(reportError(err, "加载防火墙规则失败"));
      } finally {
        setLoading(false);
      }
    },
    [backend, keyword, direction, disabled],
  );

  useEffect(() => {
    load("", "");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [backend, disabled]);

  const handleDelete = async (rule: FirewallRule) => {
    try {
      await deleteFirewallRule(rule);
      message.success("规则已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除规则失败"));
    }
  };

  const columns: ColumnsType<FirewallRule> = buildRuleColumns(handleDelete);

  // 默认隐藏 Docker 生成的规则（DOCKER 链 / 网桥 / 网段），开关可查看全部
  const hiddenDockerCount = useMemo(
    () => rows.filter((r) => isDockerRule(r)).length,
    [rows],
  );
  const visibleRows = useMemo(
    () => (hideDocker ? rows.filter((r) => !isDockerRule(r)) : rows),
    [rows, hideDocker],
  );

  return (
    <div>
      <Card size="small" className="fw-filter-bar">
        <Space wrap>
          <Select
            value={direction}
            style={{ width: 130 }}
            onChange={(v) => {
              setDirection(v);
              load(keyword, v);
            }}
            options={[
              { value: "", label: "全部方向" },
              { value: "in", label: "入站" },
              { value: "out", label: "出站" },
            ]}
          />
          <Input.Search
            placeholder="按端口 / IP / 表链过滤"
            style={{ width: 240 }}
            value={keyword}
            allowClear
            onChange={(e) => setKeyword(e.target.value)}
            onSearch={(v) => load(v, direction)}
          />
          <Button icon={<ReloadOutlined />} onClick={() => load()}>
            刷新
          </Button>
          <Space>
            <Switch
              checked={hideDocker}
              onChange={setHideDocker}
              checkedChildren="隐藏 Docker 规则"
              unCheckedChildren="显示 Docker 规则"
            />
            {hideDocker && hiddenDockerCount > 0 && (
              <span className="fw-docker-count">
                已隐藏 {hiddenDockerCount} 条 Docker 规则
              </span>
            )}
          </Space>
          <Button
            icon={<SafetyCertificateOutlined />}
            disabled={disabled}
            onClick={() => setCheckOpen(!checkOpen)}
          >
            {checkOpen ? "收起体检" : "规则体检"}
          </Button>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            disabled={disabled}
            onClick={() => setFormOpen(true)}
          >
            新增规则
          </Button>
        </Space>
      </Card>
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
            : hideDocker && hiddenDockerCount > 0
              ? `仅展示非 Docker 规则（已隐藏 ${hiddenDockerCount} 条），可关闭「隐藏 Docker 规则」查看全部`
              : "暂无规则（主机上未配置访问控制规则）",
        }}
      />
      <RuleFormModal
        open={formOpen}
        backend={backend}
        onCancel={() => setFormOpen(false)}
        onSuccess={() => {
          setFormOpen(false);
          load();
        }}
      />
    </div>
  );
}
