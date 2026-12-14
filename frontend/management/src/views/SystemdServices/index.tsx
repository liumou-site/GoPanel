/**
 * systemd 服务（宿主机）
 *
 * 与「服务管理」的区别：服务管理是 catalog 内的常用服务卡片；
 * 本页直接枚举 systemd 实际加载 / 安装的全部 .service 与 .timer，
 * 支持搜索、状态筛选、启停重启、开机自启与 status / journalctl 排障。
 */
import { useMemo, useState } from "react";
import { Alert, Button, Card, Empty, Input, Select, Space } from "antd";
import {
  ClockCircleOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import Table from "antd/es/table";
import PageTitle from "@/components/PageTitle";
import { useSystemdServices } from "@/hooks/useSystemdServices";
import SystemdDetailDrawer from "./SystemdDetailDrawer";
import { SystemdColumns } from "./SystemdColumns";
import { timerColumns } from "./TimerColumns";
import "./systemd.css";

const STATE_OPTIONS = [
  { value: "all", label: "全部状态" },
  { value: "active", label: "运行中" },
  { value: "inactive", label: "已停止" },
  { value: "failed", label: "运行失败" },
  { value: "not-loaded", label: "未加载" },
];

export default function ManagerSystemdServices() {
  const data = useSystemdServices();
  const [keyword, setKeyword] = useState("");
  const [state, setState] = useState("all");

  const units = data.inventory?.units ?? [];
  const timers = data.inventory?.timers ?? [];
  const timerKeyword = keyword.trim().toLowerCase();
  const timerRows = useMemo(() => {
    if (!timerKeyword) return timers;
    return timers.filter(
      (t) =>
        t.name.toLowerCase().includes(timerKeyword) ||
        t.description.toLowerCase().includes(timerKeyword),
    );
  }, [timerKeyword, timers]);
  const summary = useMemo(
    () => ({
      total: units.length,
      running: units.filter((u) => u.running).length,
      failed: units.filter((u) => u.failed).length,
      enabled: units.filter((u) => u.enabled).length,
    }),
    [units],
  );
  const rows = useMemo(() => {
    const key = keyword.trim().toLowerCase();
    return units.filter((unit) => {
      const matchState =
        state === "all"
          ? true
          : state === "not-loaded"
            ? unit.load_state === "not-loaded"
            : unit.active_state === state;
      const matchKeyword =
        !key ||
        unit.name.toLowerCase().includes(key) ||
        unit.description.toLowerCase().includes(key);
      return matchState && matchKeyword;
    });
  }, [keyword, state, units]);

  return (
    <div className="sd-page">
      <PageTitle
        title="systemd 服务"
        subTitle="枚举宿主机全部 .service 单元，支持启停、开机自启与日志排障"
      />

      {!data.inventory?.systemd && data.inventory && (
        <Alert
          type="error"
          showIcon
          className="sd-alert"
          message="当前环境未检测到 systemd"
          description={data.inventory.hint || "服务列表与启停操作不可用"}
        />
      )}
      {data.inventory?.warning && (
        <Alert
          type="warning"
          showIcon
          className="sd-alert"
          message="部分服务信息读取不完整"
          description={data.inventory.warning}
        />
      )}

      <div className="sd-summary">
        {[
          { key: "total", label: "全部单元", value: summary.total },
          { key: "running", label: "运行中", value: summary.running },
          { key: "failed", label: "运行失败", value: summary.failed },
          { key: "enabled", label: "开机自启", value: summary.enabled },
        ].map((item) => (
          <Card
            key={item.key}
            size="small"
            className={`sd-sum-card sd-sum-${item.key}`}
          >
            <div className="sd-sum-label">{item.label}</div>
            <div className="sd-sum-value">{item.value}</div>
          </Card>
        ))}
      </div>

      <Card
        size="small"
        className="sd-list-card"
        title={
          <Space size={6}>
            <ClockCircleOutlined />
            <span>定时任务（systemd timer）</span>
            <span className="sd-count">{timerRows.length}</span>
          </Space>
        }
      >
        <Table
          rowKey="name"
          size="small"
          loading={data.loading}
          columns={timerColumns(
            data.busyUnit,
            data.openDetail,
            (name, action, label) => {
              void data.run(name, action, label);
            },
          )}
          dataSource={timerRows}
          pagination={false}
          scroll={{ x: 980 }}
          locale={{
            emptyText: (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description="宿主机没有 systemd 定时任务"
              />
            ),
          }}
        />
      </Card>

      <Card size="small" className="sd-list-card">
        <div className="sd-toolbar">
          <Space wrap size={8}>
            <Input
              allowClear
              prefix={<SearchOutlined />}
              placeholder="搜索 unit 名或描述"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              className="sd-search"
            />
            <Select
              value={state}
              options={STATE_OPTIONS}
              onChange={setState}
              className="sd-state-select"
            />
            <span className="sd-count">
              {rows.length} / {units.length}
            </span>
          </Space>
          <Button
            icon={<ReloadOutlined />}
            loading={data.loading}
            onClick={data.refresh}
          >
            刷新
          </Button>
        </div>

        <Table
          rowKey="name"
          size="small"
          loading={data.loading}
          columns={SystemdColumns({
            busyUnit: data.busyUnit,
            onDetail: data.openDetail,
            onAction: (name, action, label) => {
              void data.run(name, action, label);
            },
          })}
          dataSource={rows}
          pagination={{
            pageSize: 12,
            showSizeChanger: true,
            showTotal: (total) => `共 ${total} 个单元`,
          }}
          scroll={{ x: 980 }}
          locale={{
            emptyText: (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={
                  data.inventory && !data.inventory.systemd
                    ? "当前环境不支持 systemd"
                    : "没有匹配的 .service 单元"
                }
              />
            ),
          }}
        />
      </Card>

      <SystemdDetailDrawer
        open={data.detailOpen}
        detail={data.detail}
        loading={data.detailLoading}
        onClose={data.closeDetail}
      />
    </div>
  );
}
