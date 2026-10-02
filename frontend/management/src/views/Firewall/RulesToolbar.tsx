/**
 * 防火墙规则筛选工具栏
 *
 * 筛选维度：方向 / 动作 / 协议 / 端口 / 来源地址 / 关键字。
 * 下拉变更即时查询；输入框回车或点搜索图标查询（与「关键字」既有交互一致）。
 * 筛选状态由 RulesTab 持有，本组件只负责展示与回调。
 */
import { Button, Card, Input, Select, Space } from "antd";
import {
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
} from "@ant-design/icons";

/** 规则筛选条件（空字符串 = 该维度不过滤） */
export interface RuleFilterValues {
  /** 方向 in/out */
  direction: string;
  /** 动作 allow/deny/reject */
  action: string;
  /** 协议 tcp/udp */
  protocol: string;
  /** 端口：单端口 / 列表 / 范围 */
  port: string;
  /** 来源地址：IP 或 CIDR 片段 */
  source: string;
  /** 关键字：端口 / IP / 表链 / 备注 / 原始文本 */
  keyword: string;
}

const DIRECTION_OPTIONS = [
  { value: "", label: "全部方向" },
  { value: "in", label: "入站" },
  { value: "out", label: "出站" },
];

const ACTION_OPTIONS = [
  { value: "", label: "全部动作" },
  { value: "allow", label: "放行" },
  { value: "deny", label: "拒绝" },
  { value: "reject", label: "拒绝(ICMP)" },
];

const PROTOCOL_OPTIONS = [
  { value: "", label: "全部协议" },
  { value: "tcp", label: "TCP" },
  { value: "udp", label: "UDP" },
];

interface RulesToolbarProps {
  /** 当前筛选条件（必填） */
  value: RuleFilterValues;
  /** 变更筛选条件；query=true 时同时触发查询（下拉即时查询用） */
  onChange: (patch: Partial<RuleFilterValues>, query?: boolean) => void;
  /** 按当前条件重新查询 */
  onQuery: () => void;
  /** 已过滤掉的 Docker 自动规则条数（>0 时给出提示） */
  dockerFiltered: number;
  /** 体检面板是否展开 */
  checkOpen: boolean;
  /** 展开 / 收起体检面板 */
  onToggleCheck: () => void;
  /** 打开新增规则弹窗 */
  onCreate: () => void;
  /** 当前防火墙实现是否可管理规则 */
  disabled?: boolean;
}

export default function RulesToolbar({
  value,
  onChange,
  onQuery,
  dockerFiltered,
  checkOpen,
  onToggleCheck,
  onCreate,
  disabled,
}: RulesToolbarProps) {
  return (
    <Card size="small" className="fw-filter-bar">
      <Space wrap>
        <Select
          value={value.direction}
          style={{ width: 120 }}
          onChange={(v) => onChange({ direction: v }, true)}
          options={DIRECTION_OPTIONS}
        />
        <Select
          value={value.action}
          style={{ width: 130 }}
          onChange={(v) => onChange({ action: v }, true)}
          options={ACTION_OPTIONS}
        />
        <Select
          value={value.protocol}
          style={{ width: 120 }}
          onChange={(v) => onChange({ protocol: v }, true)}
          options={PROTOCOL_OPTIONS}
        />
        <Input.Search
          placeholder="端口 80 / 8000-9000"
          style={{ width: 170 }}
          value={value.port}
          allowClear
          onChange={(e) => onChange({ port: e.target.value }, false)}
          onSearch={onQuery}
        />
        <Input.Search
          placeholder="来源 IP / CIDR"
          style={{ width: 170 }}
          value={value.source}
          allowClear
          onChange={(e) => onChange({ source: e.target.value }, false)}
          onSearch={onQuery}
        />
        <Input.Search
          placeholder="关键字：表链 / 备注"
          style={{ width: 180 }}
          value={value.keyword}
          allowClear
          onChange={(e) => onChange({ keyword: e.target.value }, false)}
          onSearch={onQuery}
        />
        <Button icon={<ReloadOutlined />} onClick={onQuery}>
          刷新
        </Button>
        {/* Docker 自动配置的规则一律不展示，这里只说明过滤掉了多少条 */}
        {dockerFiltered > 0 && (
          <span className="fw-docker-count">
            已过滤 {dockerFiltered} 条 Docker 自动规则
          </span>
        )}
        <Button
          icon={<SafetyCertificateOutlined />}
          disabled={disabled}
          onClick={onToggleCheck}
        >
          {checkOpen ? "收起体检" : "规则体检"}
        </Button>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={disabled}
          onClick={onCreate}
        >
          新增规则
        </Button>
      </Space>
    </Card>
  );
}
