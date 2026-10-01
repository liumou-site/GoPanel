/** 防火墙规则标签页：筛选 + 新增 + 删除 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Input, Select, Space, Table, message } from "antd";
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
        dataSource={rows}
        pagination={false}
        scroll={{ x: 1220 }}
        locale={{
          emptyText: disabled
            ? "当前防火墙实现不支持规则管理"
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
