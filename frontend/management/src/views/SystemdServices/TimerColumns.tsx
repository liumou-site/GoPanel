/**
 * systemd 定时任务表格列定义（触发时间由 systemd 以人类可读格式给出）。
 *
 * 从 index.tsx 拆出的原因：gvt 单文件行数门禁（.tsx 上限 300 行），
 * 定时任务列自成一体，独立后便于后续扩展调度字段展示。
 */
import { Button, Space, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { SystemdTimer } from "@/types/systemd/response";

/** 定时任务表格列 */
export function timerColumns(
  busyUnit: string,
  onDetail: (name: string) => void,
  onAction: (
    name: string,
    action: "start" | "stop" | "enable" | "disable",
    label: string,
  ) => void,
): ColumnsType<SystemdTimer> {
  return [
    {
      title: "定时任务",
      key: "name",
      width: 260,
      render: (_, t) => (
        <div>
          <div className="sd-unit-name">{t.name}</div>
          {t.description && <div className="sd-unit-desc">{t.description}</div>}
        </div>
      ),
    },
    {
      title: "调度",
      dataIndex: "schedule",
      width: 200,
      render: (v: string) => v || "-",
    },
    {
      title: "触发服务",
      dataIndex: "triggers_unit",
      width: 180,
      render: (v: string) => v || "-",
    },
    {
      title: "上次触发",
      dataIndex: "last_trigger",
      width: 180,
      render: (v: string) => v || "-",
    },
    {
      title: "下次触发",
      dataIndex: "next_elapse",
      width: 180,
      render: (v: string) => v || "-",
    },
    {
      title: "状态",
      key: "state",
      width: 140,
      render: (_, t) => (
        <Space size={4} wrap>
          <Tag color={t.active ? "processing" : "default"}>
            {t.active ? "等待中" : "已停止"}
          </Tag>
          <Tag color={t.enabled ? "success" : "default"}>
            {t.enabled ? "自启" : "不自启"}
          </Tag>
        </Space>
      ),
    },
    {
      title: "操作",
      key: "actions",
      width: 200,
      render: (_, t) => (
        <Space size={4} wrap>
          <Button type="link" size="small" onClick={() => onDetail(t.name)}>
            详情
          </Button>
          {t.actionable && (
            <>
              <Button
                type="link"
                size="small"
                disabled={busyUnit === t.name}
                onClick={() =>
                  onAction(
                    t.name,
                    t.active ? "stop" : "start",
                    t.active ? "停止" : "启动",
                  )
                }
              >
                {t.active ? "停止" : "启动"}
              </Button>
              <Button
                type="link"
                size="small"
                disabled={busyUnit === t.name}
                onClick={() =>
                  onAction(
                    t.name,
                    t.enabled ? "disable" : "enable",
                    t.enabled ? "关闭自启" : "开启自启",
                  )
                }
              >
                {t.enabled ? "关闭自启" : "开启自启"}
              </Button>
            </>
          )}
        </Space>
      ),
    },
  ];
}
