/**
 * 宿主机体检页
 *
 * 自上而下四块：本机结论摘要 → 总分与维度扣分 → 多节点总览 → 逐条明细。
 * 前两块看「健康到什么程度」，第三块看「比其他机器差在哪」，最后才是
 * 逐条处理建议。纯只读，不提供任何改动宿主机的动作。
 */

import { useMemo, useState } from "react";
import { Alert, Card, Empty, Table } from "antd";
import type { SystemCheckItem } from "@/types/system/response";
import CheckSummary from "./summary";
import CheckScorePanel from "./score";
import CheckNodesPanel from "./nodes";
import CheckToolbar, { type CategoryFilter, type LevelFilter } from "./toolbar";
import CheckConfigModal from "./ConfigModal";
import { useCheckColumns } from "./columns";
import { useSystemCheck } from "./hooks";
import "./check.css";

export default function SystemCheckPage() {
  const { report, nodes, loading, recheck } = useSystemCheck();
  const [level, setLevel] = useState<LevelFilter>("all");
  const [category, setCategory] = useState<CategoryFilter>("all");
  const [hideOK, setHideOK] = useState(true);
  // 配置弹窗：体检项带 config 标记时由「去配置」打开，配置成功后重新体检
  const [configItem, setConfigItem] = useState<SystemCheckItem | null>(null);
  const columns = useCheckColumns((item) => setConfigItem(item));

  const rows = useMemo<SystemCheckItem[]>(() => {
    const items = report?.items ?? [];
    return items.filter((item) => {
      if (hideOK && item.level === "ok") return false;
      if (!hideOK && level !== "all" && item.level !== level) return false;
      if (category !== "all" && item.category !== category) return false;
      return true;
    });
  }, [report, level, category, hideOK]);

  return (
    <div className="check-page">
      <CheckSummary report={report} loading={loading} onRecheck={recheck} />

      <CheckScorePanel score={report?.score} loading={loading} />

      <CheckNodesPanel summary={nodes} loading={loading} />

      {report?.unsupported ? (
        <Alert
          type="warning"
          showIcon
          title="当前系统不支持宿主机体检"
          description="挂载表、fstab 与 inode 采集依赖 Linux 的 /proc 与 statfs，本机已跳过采集。"
        />
      ) : null}

      {report && !report.healthy && !report.unsupported ? (
        <Alert
          type="warning"
          showIcon
          title="体检发现需要处理的问题"
          description="按「必须处理 → 建议处理」的顺序逐条处理；表格中已给出可直接执行的处理建议。"
        />
      ) : null}

      <Card size="small" loading={loading && !report}>
        <CheckToolbar
          level={level}
          category={category}
          hideOK={hideOK}
          onLevelChange={setLevel}
          onCategoryChange={setCategory}
          onHideOKChange={setHideOK}
        />
        <Table<SystemCheckItem>
          rowKey={(record) =>
            `${record.category}-${record.level}-${record.title}`
          }
          size="small"
          columns={columns}
          dataSource={rows}
          pagination={false}
          scroll={{ x: 720 }}
          locale={{
            emptyText: (
              <Empty
                description={
                  report?.healthy
                    ? "全部体检项正常，没有需要处理的问题"
                    : "没有符合条件的体检项"
                }
              />
            ),
          }}
        />
      </Card>

      <CheckConfigModal
        item={configItem}
        onClose={() => setConfigItem(null)}
        onDone={() => void recheck()}
      />
    </div>
  );
}
