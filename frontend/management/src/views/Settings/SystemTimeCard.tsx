/**
 * 系统设置 — 时间同步卡片
 *
 * 通过面板内置 SNTP 客户端查询 NTP 服务器（默认 ntp.aliyun.com，可自定义，
 * 最多 3 个）后校准系统时钟；支持单服务器连通性测试（只查偏移不改时间）。
 */
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Select,
  Space,
  Tag,
  Typography,
} from "antd";
import { FieldTimeOutlined, SyncOutlined } from "@ant-design/icons";
import type { SystemTimeState } from "@/types/manager/settings/system";

/** NTP 测试结束后的结果提示（后台任务摘要 / 失败原因） */
interface TestFeedback {
  ok: boolean;
  message: string;
}

interface Props {
  time: SystemTimeState | null;
  ntpServers: string[];
  acting: string;
  loading: boolean;
  testFeedback: TestFeedback | null;
  onNtpServersChange: (value: string[]) => void;
  onTest: () => void;
  /** withServers=true 按当前输入的服务器同步（并保存），false 用已保存配置 */
  onSync: (withServers: boolean) => void;
}

export default function SystemTimeCard({
  time,
  ntpServers,
  acting,
  loading,
  testFeedback,
  onNtpServersChange,
  onTest,
  onSync,
}: Props) {
  const pending = loading && !time;
  return (
    <Card size="small" title="时间同步">
      <Descriptions size="small" column={2} bordered>
        <Descriptions.Item label="本机时间">
          {time?.now || (pending ? "加载中…" : "-")}
        </Descriptions.Item>
        <Descriptions.Item label="UTC 时间">
          {time?.utc || (pending ? "加载中…" : "-")}
        </Descriptions.Item>
        <Descriptions.Item label="系统 NTP 自动同步">
          {!time ? (
            pending ? (
              "加载中…"
            ) : (
              "-"
            )
          ) : time.ntp_active ? (
            <Tag color="green">
              开启{time.ntp_service ? `（${time.ntp_service}）` : ""}
            </Tag>
          ) : (
            <Tag>关闭</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="最近同步">
          {!time
            ? pending
              ? "加载中…"
              : "-"
            : time.settings?.last_sync || "未同步过"}
          {time?.settings?.last_server
            ? `（${time.settings.last_server}，偏移 ${time.settings.offset_ms}ms）`
            : ""}
        </Descriptions.Item>
      </Descriptions>
      <div style={{ marginTop: 12 }}>
        <Typography.Text strong style={{ display: "block", marginBottom: 4 }}>
          NTP 服务器（默认 ntp.aliyun.com，最多 3 个）
        </Typography.Text>
        <Select
          mode="tags"
          style={{ width: "100%" }}
          placeholder="ntp.aliyun.com"
          value={ntpServers}
          onChange={onNtpServersChange}
          tokenSeparators={[",", "，", " "]}
          options={[
            { value: "ntp.aliyun.com" },
            { value: "ntp1.aliyun.com" },
            { value: "time.cloudflare.com" },
            { value: "pool.ntp.org" },
          ]}
        />
      </div>
      <Space style={{ marginTop: 12 }} wrap>
        <Button
          icon={<FieldTimeOutlined />}
          loading={acting === "test"}
          onClick={onTest}
        >
          测试首个服务器
        </Button>
        <Button
          type="primary"
          icon={<SyncOutlined />}
          loading={acting === "sync"}
          onClick={() => onSync(true)}
        >
          按以上服务器同步
        </Button>
        <Button
          icon={<SyncOutlined />}
          loading={acting === "sync"}
          onClick={() => onSync(false)}
        >
          用已保存配置同步
        </Button>
      </Space>
      {testFeedback && (
        <Alert
          type={testFeedback.ok ? "success" : "error"}
          showIcon
          style={{ marginTop: 12 }}
          title={testFeedback.message}
        />
      )}
      {time?.warnings.map((item) => (
        <Alert
          key={item}
          type="warning"
          showIcon
          style={{ marginTop: 12 }}
          title={item}
        />
      ))}
      <Alert
        type="info"
        showIcon
        style={{ marginTop: 12 }}
        title="同步说明"
        description="同步通过面板内置 SNTP 客户端查询 NTP 服务器（UDP 123）后校准系统时钟，不依赖本机安装 chrony/ntpdate。若系统 NTP 自动同步处于开启状态，校准前会先将其关闭（timedatectl set-ntp false），需要恢复自动同步请在系统上执行 timedatectl set-ntp true。"
      />
    </Card>
  );
}
