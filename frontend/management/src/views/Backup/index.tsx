/**
 * 备份中心
 *
 * 统一管理备份记录、备份账号与定时计划：
 * - 概览统计条（总数 / 成功 / 失败 / 占用空间）
 * - 备份记录：筛选、下载、恢复、删除
 * - 备份账号：LOCAL 内置 + S3 兼容账号，连通性测试
 * - 备份计划：cron 表达式 + 保留份数 + 立即执行
 *
 * 支持 URL query 预选（从应用 / 数据库页跳转）：
 * ?target_type=app&target_id=1&tab=records
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Tabs, message } from "antd";
import {
  CloudUploadOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { useSearchParams } from "react-router-dom";
import PageTitle from "@/components/PageTitle";
import { reportError } from "@/utils/error";
import { getBackupStats } from "@/api/backup";
import type { BackupStats } from "@/types/backup/response";
import { humanSize } from "./backupCommon";
import RecordsTab from "./RecordsTab";
import AccountsTab from "./AccountsTab";
import PlansTab from "./PlansTab";
import BackupRunModal from "./BackupRunModal";
import PlanFormModal from "./PlanFormModal";
import "./backup.css";

export default function BackupCenter() {
  const [searchParams] = useSearchParams();
  const [tab, setTab] = useState(searchParams.get("tab") || "records");
  const [stats, setStats] = useState<BackupStats | null>(null);
  const [runOpen, setRunOpen] = useState(false);
  const [planOpen, setPlanOpen] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);

  const loadStats = useCallback(async () => {
    try {
      setStats(await getBackupStats());
    } catch (err) {
      reportError(err, "查询备份统计");
    }
  }, []);

  useEffect(() => {
    void loadStats();
  }, [loadStats, refreshKey]);

  const refresh = () => setRefreshKey((k) => k + 1);

  const statCards = [
    { label: "备份总数", value: String(stats?.total ?? 0) },
    { label: "成功", value: String(stats?.success ?? 0) },
    { label: "失败", value: String(stats?.failed ?? 0) },
    { label: "占用空间", value: humanSize(stats?.total_size ?? 0) },
  ];

  return (
    <div className="backup-center">
      <PageTitle
        title="备份中心"
        extra={
          <>
            <Button icon={<ReloadOutlined />} onClick={refresh}>
              刷新
            </Button>
            <Button
              icon={<PlusOutlined />}
              onClick={() => {
                // 新建表单挂在页面顶层：Tabs 未激活的页签不会挂载，
                // 这里不能依赖「备份计划」页签里的 PlansTab 来渲染弹窗。
                setPlanOpen(true);
              }}
            >
              新建计划
            </Button>
            <Button
              type="primary"
              icon={<CloudUploadOutlined />}
              onClick={() => setRunOpen(true)}
            >
              立即备份
            </Button>
          </>
        }
      />
      <div className="backup-stats">
        {statCards.map((card) => (
          <Card key={card.label} size="small" className="backup-stat-card">
            <div className="backup-stat-value">{card.value}</div>
            <div className="backup-stat-label">{card.label}</div>
          </Card>
        ))}
      </div>
      <Card size="small">
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={[
            {
              key: "records",
              label: "备份记录",
              children: (
                <RecordsTab
                  refreshKey={refreshKey}
                  preselect={{
                    targetType: searchParams.get("target_type") || undefined,
                    keyword: searchParams.get("keyword") || undefined,
                  }}
                  onChanged={refresh}
                />
              ),
            },
            {
              key: "accounts",
              label: "备份账号",
              children: (
                <AccountsTab refreshKey={refreshKey} onChanged={refresh} />
              ),
            },
            {
              key: "plans",
              label: "备份计划",
              children: (
                <PlansTab refreshKey={refreshKey} onChanged={refresh} />
              ),
            },
          ]}
        />
      </Card>
      <BackupRunModal
        open={runOpen}
        preselect={{
          targetType: searchParams.get("target_type") || undefined,
          targetId: searchParams.get("target_id") || undefined,
          targetPath: searchParams.get("target_path") || undefined,
        }}
        onClose={() => setRunOpen(false)}
        onDone={(taskId) => {
          message.success(`备份任务已创建（${taskId}），可在任务中心查看进度`);
          refresh();
        }}
      />
      {/* 新建计划表单置于 Tabs 之外：顶部全局按钮在任何页签下都能弹出，
          创建成功后 refreshKey 变化会让「备份计划」列表重新拉取。 */}
      <PlanFormModal
        open={planOpen}
        plan={null}
        onClose={() => setPlanOpen(false)}
        onSaved={refresh}
      />
    </div>
  );
}
