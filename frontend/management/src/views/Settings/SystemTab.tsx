/**
 * 系统设置 — 主机名 / 时区 / 时间同步
 *
 * - 主机名：HostnameCard（hostnamectl，无 systemd 回退 /etc/hostname + hostname）
 * - 时区：TimezoneCard（zoneinfo 枚举 + 模糊搜索，不允许任意输入）
 * - 时间同步：SystemTimeCard（内置 SNTP 查询后校准；连通性测试走后台任务）
 *
 * 三个信息接口独立容错：任一接口失败时其余信息仍正常展示，避免一个异常
 * 把主机名 / 时区 / 当前时间整块清空。
 */
import { Space, message } from "antd";
import { useCallback, useEffect, useState } from "react";
import {
  applyTimeSync,
  getSystemHostname,
  getSystemTimezone,
  getTimeSyncState,
  listSystemTimezones,
  setSystemHostname,
  setSystemTimezone,
  testNTPServer,
} from "@/api/system_settings";
import type {
  SystemHostnameInfo,
  SystemTimeState,
  SystemTimezoneInfo,
} from "@/types/manager/settings/system";
import type { TaskItem } from "@/types/task/response";
import { reportError } from "@/utils/error";
import HostnameCard from "@/views/Settings/HostnameCard";
import SystemTimeCard from "@/views/Settings/SystemTimeCard";
import TimeSyncTestModal from "@/views/Settings/TimeSyncTestModal";
import TimezoneCard from "@/views/Settings/TimezoneCard";

/** NTP 测试结束后的结果提示（成功摘要 / 失败原因由任务中心提供） */
interface TestFeedback {
  ok: boolean;
  message: string;
}

export default function SystemTab() {
  const [hostname, setHostnameInfo] = useState<SystemHostnameInfo | null>(null);
  const [timezone, setTimezoneInfo] = useState<SystemTimezoneInfo | null>(null);
  const [time, setTimeState] = useState<SystemTimeState | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState("");

  const [tzList, setTzList] = useState<string[]>([]);
  const [ntpServers, setNtpServers] = useState<string[]>([]);
  const [testTask, setTestTask] = useState<{
    id: string;
    server: string;
  } | null>(null);
  const [testFeedback, setTestFeedback] = useState<TestFeedback | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    const [hRes, tzRes, tRes] = await Promise.allSettled([
      getSystemHostname(),
      getSystemTimezone(),
      getTimeSyncState(),
    ]);
    const failed: string[] = [];
    const reasons: unknown[] = [];
    if (hRes.status === "fulfilled") {
      setHostnameInfo(hRes.value);
    } else {
      failed.push("主机名");
      reasons.push(hRes.reason);
    }
    if (tzRes.status === "fulfilled") {
      setTimezoneInfo(tzRes.value);
    } else {
      failed.push("时区");
      reasons.push(tzRes.reason);
    }
    if (tRes.status === "fulfilled") {
      const state = tRes.value;
      setTimeState(state);
      setNtpServers((prev) =>
        prev.length > 0 ? prev : state.settings?.servers || [],
      );
    } else {
      failed.push("时间同步");
      reasons.push(tRes.reason);
    }
    if (failed.length > 0) {
      const title =
        failed.length === 3
          ? "加载系统信息失败"
          : `部分系统信息加载失败（${failed.join("、")}）`;
      const text = reportError(reasons[0], title);
      if (failed.length === 3) {
        message.error(text);
      } else {
        message.warning(text);
      }
    }
    setLoading(false);
  }, []);

  useEffect(() => {
    load();
    listSystemTimezones()
      .then(setTzList)
      .catch((err) => {
        setTzList([]);
        message.warning(reportError(err, "加载时区列表失败"));
      });
  }, [load]);

  const act = async (name: string, fn: () => Promise<unknown>) => {
    setActing(name);
    try {
      await fn();
      await load();
      message.success("操作成功");
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    } finally {
      setActing("");
    }
  };

  const saveHostname = (name: string) => {
    void act("hostname", () => setSystemHostname(name));
  };

  const saveTimezone = (tz: string) => {
    void act("timezone", () => setSystemTimezone(tz));
  };

  const syncTime = (withServers: boolean) => {
    if (withServers && ntpServers.length === 0) {
      message.warning("请至少填写一个 NTP 服务器");
      return;
    }
    void act("sync", () =>
      applyTimeSync(withServers ? ntpServers.map((s) => s.trim()) : undefined),
    );
  };

  const testServer = async () => {
    const server = ntpServers[0]?.trim();
    if (!server) {
      message.warning("请先填写 NTP 服务器");
      return;
    }
    setActing("test");
    try {
      const res = await testNTPServer(server);
      setTestFeedback(null);
      setTestTask({ id: res.task_id, server });
    } catch (err) {
      message.error(reportError(err, "创建测试任务失败"));
    } finally {
      setActing("");
    }
  };

  /** 后台测试任务结束：成功摘要 / 失败原因写入卡片；弹窗保留结果由用户关闭 */
  const handleTestDone = (task: TaskItem) => {
    if (task.status === "success") {
      setTestFeedback({
        ok: true,
        message: task.result || "NTP 服务器测试成功",
      });
      return;
    }
    setTestFeedback({
      ok: false,
      message:
        task.status === "canceled"
          ? "NTP 测试已取消"
          : task.error_msg || "NTP 服务器测试失败",
    });
  };

  return (
    <Space orientation="vertical" size={16} style={{ width: "100%" }}>
      <HostnameCard
        hostname={hostname}
        loading={loading}
        acting={acting === "hostname"}
        onRefresh={load}
        onSave={saveHostname}
      />
      <TimezoneCard
        timezone={timezone}
        time={time}
        loading={loading}
        acting={acting === "timezone"}
        timezones={tzList}
        onSave={saveTimezone}
      />
      <SystemTimeCard
        time={time}
        ntpServers={ntpServers}
        acting={acting}
        loading={loading}
        testFeedback={testFeedback}
        onNtpServersChange={setNtpServers}
        onTest={testServer}
        onSync={syncTime}
      />
      <TimeSyncTestModal
        task={testTask}
        onDone={handleTestDone}
        onClose={() => setTestTask(null)}
      />
    </Space>
  );
}
