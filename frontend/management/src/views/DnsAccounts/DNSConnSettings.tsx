/** DNS 账号后台定时连接检测设置卡片（开关 + 周期），保存后由后端调度器按周期执行 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Form, InputNumber, message, Space, Switch } from "antd";
import { ClockCircleOutlined, SaveOutlined } from "@ant-design/icons";
import { getDNSConnSettings, saveDNSConnSettings } from "@/api/dns_account";
import { reportError } from "@/utils/error";

/** 检测周期取值范围（与后端 connCheckMin/MaxInterval 一致） */
const MIN_INTERVAL = 5;
const MAX_INTERVAL = 1440;

interface DNSConnSettingsProps {
  /** 保存成功后回调（父级可刷新列表以拉取最新检测时间） */
  onSaved?: () => void;
}

export default function DNSConnSettings({ onSaved }: DNSConnSettingsProps) {
  const [enabled, setEnabled] = useState(false);
  const [interval, setIntervalValue] = useState(60);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await getDNSConnSettings();
      setEnabled(!!res.enabled);
      setIntervalValue(res.interval_minutes || 60);
    } catch (err) {
      message.error(reportError(err, "加载定时检测设置失败"));
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const handleSave = async () => {
    setSaving(true);
    try {
      await saveDNSConnSettings({
        enabled,
        interval_minutes: interval || 60,
      });
      message.success("定时检测设置已保存");
      onSaved?.();
    } catch (err) {
      message.error(reportError(err, "保存定时检测设置失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card size="small" title="后台定时检测" style={{ marginBottom: 16 }}>
      <Form layout="inline">
        <Form.Item label="启用定时检测">
          <Switch checked={enabled} onChange={setEnabled} />
        </Form.Item>
        <Form.Item label="检测周期（分钟）">
          <InputNumber
            min={MIN_INTERVAL}
            max={MAX_INTERVAL}
            value={interval}
            onChange={(v) => setIntervalValue(v ?? 60)}
            disabled={!enabled}
            style={{ width: 120 }}
          />
        </Form.Item>
        <Form.Item>
          <Space>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={handleSave}
            >
              保存
            </Button>
            <Button icon={<ClockCircleOutlined />} onClick={load}>
              重新读取
            </Button>
          </Space>
        </Form.Item>
      </Form>
      <div className="dns-conn-tip">
        启用后由面板后台按周期自动检测全部账号连接状态，结果回写列表；周期范围{" "}
        {MIN_INTERVAL}~{MAX_INTERVAL} 分钟，修改后下一轮生效，无需重启。
      </div>
    </Card>
  );
}
