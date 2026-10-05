/**
 * 系统定时任务管理页
 *
 * 管理范围：用户 crontab（/var/spool/cron*）、/etc/crontab、/etc/cron.d/*。
 * 支持来源类型 / 执行用户 / 启用状态 / 关键字组合筛选，以及新增、编辑、
 * 启用/禁用（行首注释）与删除。
 */
import { useCallback, useEffect, useState } from "react";
import PageTitle from "@/components/PageTitle";
import { Button, Card, Empty, Form, Table, message } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import JobFormModal, { type JobFormValues } from "./JobFormModal";
import CronFilters, { type CronFiltersValue } from "./CronFilters";
import { cronColumns } from "./CronColumns";
import {
  createCronJob,
  deleteCronJob,
  getCronList,
  toggleCronJob,
  updateCronJob,
  type CronJobPayload,
} from "@/api/cron";
import type { CronJob } from "@/types/cron/response";
import { reportError } from "@/utils/error";

export default function ManagerCron() {
  const [result, setResult] = useState<Awaited<
    ReturnType<typeof getCronList>
  > | null>(null);
  const [loading, setLoading] = useState(false);
  const [toggling, setToggling] = useState("");
  const [filters, setFilters] = useState<CronFiltersValue>({});
  // 执行用户下拉选项：历史加载中出现过的用户做并集，筛选后不缩水
  const [userOptions, setUserOptions] = useState<string[]>([]);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<CronJob | null>(null);
  const [form] = Form.useForm<JobFormValues>();

  const load = useCallback(
    async (override?: CronFiltersValue) => {
      const query = { ...filters, ...override };
      setLoading(true);
      try {
        const data = await getCronList({
          type: query.type,
          user: query.user,
          enabled: query.enabled,
          keyword: query.keyword,
        });
        setResult(data);
        const users = data.jobs.map((j) => j.user).filter(Boolean);
        setUserOptions((prev) =>
          Array.from(new Set([...prev, ...users])).sort(),
        );
      } catch (err) {
        message.error(reportError(err, "读取定时任务列表失败"));
      } finally {
        setLoading(false);
      }
    },
    [filters],
  );

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /** Select 类条件即改即查；关键字由查询按钮触发 */
  const changeFilter = useCallback(
    (patch: CronFiltersValue, immediate = true) => {
      setFilters((prev) => ({ ...prev, ...patch }));
      if (immediate) {
        load(patch);
      }
    },
    [load],
  );

  const openCreate = () => {
    setEditing(null);
    const firstUserSource = result?.sources.find((s) => s.type === "user");
    form.setFieldsValue({
      type: firstUserSource ? "user" : "system",
      target: firstUserSource?.user || "",
      user: "root",
      schedule: "",
      command: "",
      remark: "",
      enabled: true,
    });
    setFormOpen(true);
  };

  const openEdit = (record: CronJob) => {
    setEditing(record);
    form.setFieldsValue({
      type: record.type,
      target: record.type === "user" ? record.user : record.source,
      user: record.user,
      schedule: record.schedule,
      command: record.command,
      remark: record.remark,
      enabled: record.enabled,
    });
    setFormOpen(true);
  };

  const submit = async () => {
    const values = await form.validateFields();
    const payload: CronJobPayload = {
      type: values.type,
      target: values.target,
      user: values.user,
      schedule: values.schedule,
      command: values.command,
      remark: values.remark,
      enabled: values.enabled,
    };
    try {
      if (editing) {
        await updateCronJob(editing.id, payload);
        message.success("任务已更新");
      } else {
        await createCronJob(payload);
        message.success("任务已创建");
      }
      setFormOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "保存失败"), 6);
    }
  };

  const toggle = async (record: CronJob, enabled: boolean) => {
    setToggling(record.id);
    try {
      await toggleCronJob(record.id, enabled);
      message.success(enabled ? "已启用" : "已禁用");
      load();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    } finally {
      setToggling("");
    }
  };

  const remove = async (record: CronJob) => {
    try {
      await deleteCronJob(record.id);
      message.success("任务已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns = cronColumns({
    toggling,
    onEdit: openEdit,
    onToggle: toggle,
    onDelete: remove,
  });

  return (
    <div>
      <PageTitle
        title="定时任务"
        subTitle="管理系统定时任务（用户 crontab / /etc/crontab / /etc/cron.d）"
        extra={
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            新增任务
          </Button>
        }
      />
      <Card size="small">
        <CronFilters
          value={filters}
          userOptions={userOptions}
          loading={loading}
          onFilterChange={(patch) => changeFilter(patch)}
          onKeywordChange={(v) => changeFilter({ keyword: v }, false)}
          onSearch={() => load()}
          onRefresh={() => load()}
        />
        <Table<CronJob>
          rowKey="id"
          size="small"
          loading={loading}
          columns={columns}
          dataSource={result?.jobs || []}
          pagination={{ pageSize: 20, showSizeChanger: true }}
          locale={{ emptyText: <Empty description="暂无定时任务" /> }}
        />
      </Card>
      <JobFormModal
        open={formOpen}
        editing={!!editing}
        sources={result?.sources || []}
        form={form}
        onCancel={() => setFormOpen(false)}
        onSubmit={submit}
      />
    </div>
  );
}
