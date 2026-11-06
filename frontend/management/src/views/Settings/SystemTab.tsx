/**
 * 系统设置 — 主机名 / 时区 / 时间同步
 *
 * - 主机名：优先 hostnamectl（无 systemd 回退 /etc/hostname + hostname），
 *   /etc/hosts 中 127.0.1.1 段旧名由后端同步替换（带备份）。
 * - 时区：下拉模糊搜索（AutoComplete），候选来自后端 zoneinfo 枚举
 *   （/manager/settings/timezone/list，Asia/Shanghai 置顶），不允许手动输入任意值。
 * - 时间同步：内置 SNTP 客户端查询 NTP 服务器（默认 ntp.aliyun.com，可自定义，
 *   最多 3 个）后校准系统时钟；时间同步卡见 SystemTimeCard.tsx。
 */
import {
  Alert,
  AutoComplete,
  Button,
  Card,
  Descriptions,
  Input,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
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
  SystemTimeSyncTestResult,
  SystemTimezoneInfo,
} from "@/types/manager/settings/system";
import { reportError } from "@/utils/error";
import SystemTimeCard from "./SystemTimeCard";
import { useTimezoneOptions } from "./useTimezoneOptions";

export default function SystemTab() {
  const [hostname, setHostnameInfo] = useState<SystemHostnameInfo | null>(null);
  const [timezone, setTimezoneInfo] = useState<SystemTimezoneInfo | null>(null);
  const [time, setTimeState] = useState<SystemTimeState | null>(null);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState("");

  const [hostnameInput, setHostnameInput] = useState("");
  const [timezoneInput, setTimezoneInput] = useState("");
  const [tzList, setTzList] = useState<string[]>([]);
  const [tzSearch, setTzSearch] = useState("");
  const [ntpServers, setNtpServers] = useState<string[]>([]);
  const [testResult, setTestResult] = useState<SystemTimeSyncTestResult | null>(
    null,
  );

  /** 模糊搜索后的候选（无关键字时全量，上海置顶由后端保证） */
  const timezoneOptions = useTimezoneOptions(tzList, tzSearch);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [h, tz, t] = await Promise.all([
        getSystemHostname(),
        getSystemTimezone(),
        getTimeSyncState(),
      ]);
      setHostnameInfo(h);
      setTimezoneInfo(tz);
      setTimeState(t);
      setHostnameInput((prev) => (prev === "" ? h.static || "" : prev));
      setTimezoneInput((prev) => (prev === "" ? tz.current || "" : prev));
      setNtpServers((prev) =>
        prev.length > 0 ? prev : t.settings?.servers || [],
      );
    } catch (err) {
      message.error(reportError(err, "加载系统信息失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
    listSystemTimezones()
      .then(setTzList)
      .catch(() => setTzList([]));
  }, [load]);

  const act = async (name: string, fn: () => Promise<unknown>) => {
    setActing(name);
    try {
      await fn();
      await load();
      message.success("操作成功");
      return true;
    } catch (err) {
      message.error(reportError(err, "操作失败"));
      return false;
    } finally {
      setActing("");
    }
  };

  const saveHostname = () => {
    if (!hostnameInput.trim()) {
      message.warning("请输入主机名");
      return;
    }
    void act("hostname", () => setSystemHostname(hostnameInput.trim()));
  };

  const saveTimezone = () => {
    if (!timezoneInput.trim()) {
      message.warning("请选择时区（IANA 名称，如 Asia/Shanghai）");
      return;
    }
    void act("timezone", () => setSystemTimezone(timezoneInput.trim()));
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
    if (ntpServers.length === 0 || !ntpServers[0].trim()) {
      message.warning("请先填写 NTP 服务器");
      return;
    }
    setActing("test");
    try {
      setTestResult(await testNTPServer(ntpServers[0].trim()));
    } catch (err) {
      message.error(reportError(err, "测试失败"));
    } finally {
      setActing("");
    }
  };

  return (
    <Space direction="vertical" size={16} style={{ width: "100%" }}>
      <Card
        size="small"
        title="主机名"
        extra={
          <Button
            size="small"
            icon={<ReloadOutlined />}
            onClick={load}
            loading={loading}
          >
            刷新
          </Button>
        }
      >
        <Descriptions size="small" column={2} bordered>
          <Descriptions.Item label="静态主机名">
            <Typography.Text className="ssh-mono" copyable>
              {hostname?.static || "-"}
            </Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label="内核当前名">
            <Typography.Text className="ssh-mono" copyable>
              {hostname?.transient || "-"}
            </Typography.Text>
            {hostname && !hostname.applied && (
              <Tag style={{ marginLeft: 6 }}>与静态名不一致</Tag>
            )}
          </Descriptions.Item>
        </Descriptions>
        <Space.Compact style={{ marginTop: 12, width: "100%" }}>
          <Input
            placeholder="新主机名（如 server-01 或 panel.example.com）"
            value={hostnameInput}
            onChange={(e) => setHostnameInput(e.target.value)}
            onPressEnter={saveHostname}
            allowClear
          />
          <Button
            type="primary"
            icon={<SaveOutlined />}
            loading={acting === "hostname"}
            onClick={saveHostname}
          >
            保存
          </Button>
        </Space.Compact>
        {hostname?.warnings.map((item) => (
          <Alert
            key={item}
            type="info"
            showIcon
            style={{ marginTop: 8 }}
            message={item}
          />
        ))}
      </Card>

      <Card size="small" title="时区">
        <Descriptions size="small" column={2} bordered>
          <Descriptions.Item label="当前时区">
            <Typography.Text className="ssh-mono" copyable>
              {timezone?.current || "-"}
            </Typography.Text>
            {timezone?.current && !timezone.applied && (
              <Tag style={{ marginLeft: 6 }}>与 /etc/localtime 不一致</Tag>
            )}
          </Descriptions.Item>
          <Descriptions.Item label="当前时间">
            {time?.now || "-"}（{time?.timezone || timezone?.current || "-"}）
          </Descriptions.Item>
        </Descriptions>
        <Space.Compact style={{ marginTop: 12, width: "100%" }}>
          <AutoComplete
            style={{ width: "100%" }}
            placeholder="搜索时区（如 Shanghai、Tokyo、GMT）"
            value={timezoneInput}
            options={timezoneOptions}
            onChange={(v) => {
              setTimezoneInput(v);
              setTzSearch(v);
            }}
            onSelect={(v) => setTimezoneInput(String(v))}
            onDropdownVisibleChange={(open) => {
              if (open) setTzSearch("");
            }}
            filterOption={false}
            notFoundContent={
              tzList.length === 0 ? "时区列表加载中…" : "无匹配时区"
            }
            allowClear
          />
          <Button
            type="primary"
            icon={<SaveOutlined />}
            loading={acting === "timezone"}
            onClick={saveTimezone}
          >
            保存
          </Button>
        </Space.Compact>
      </Card>

      <SystemTimeCard
        time={time}
        ntpServers={ntpServers}
        acting={acting}
        testResult={testResult}
        onNtpServersChange={setNtpServers}
        onTest={testServer}
        onSync={syncTime}
      />
    </Space>
  );
}
