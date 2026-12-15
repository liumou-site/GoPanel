/**
 * 闲时自动更新设置面板
 *
 * 启用后，检测窗口内（默认 00:00-06:00）发现新版本会自动下载升级包并
 * 替换重启；窗口终点早于起点表示跨午夜窗口（如 22:00-06:00）。
 * 更新通道复用全局通道设置（上方在线升级面板可切换），此处不再重复提供。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Form, Switch, TimePicker, message } from "antd";
import dayjs, { type Dayjs } from "dayjs";
import { getUpgradeAutoSettings, saveUpgradeAutoSettings } from "@/api/upgrade";
import { reportError } from "@/utils/error";

const WINDOW_FORMAT = "HH:mm";
const DEFAULT_WINDOW: [string, string] = ["00:00", "06:00"];

/** "HH:mm" → 当日 dayjs；解析失败回退默认窗口，避免表单卡死 */
function toDayjs(value: string | undefined, fallbackMinute: number): Dayjs {
  const match = /^(\d{1,2}):(\d{2})$/.exec(value ?? "");
  if (match) {
    const parsed = dayjs()
      .hour(Number(match[1]))
      .minute(Number(match[2]))
      .second(0)
      .millisecond(0);
    if (parsed.isValid()) {
      return parsed;
    }
  }
  return dayjs().startOf("day").add(fallbackMinute, "minute");
}

interface AutoFormValues {
  enabled: boolean;
  window: [Dayjs, Dayjs];
}

export default function UpgradeAutoPanel() {
  const [form] = Form.useForm<AutoFormValues>();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const enabled = Form.useWatch("enabled", form) ?? false;

  const applyConfig = useCallback(
    (cfg: { enabled: boolean; window_start: string; window_end: string }) => {
      form.setFieldsValue({
        enabled: cfg.enabled,
        window: [toDayjs(cfg.window_start, 0), toDayjs(cfg.window_end, 360)],
      });
    },
    [form],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      applyConfig(await getUpgradeAutoSettings());
    } catch (err) {
      message.error(reportError(err, "加载闲时自动更新设置失败"));
    } finally {
      setLoading(false);
    }
  }, [applyConfig]);

  useEffect(() => {
    void load();
  }, [load]);

  const save = useCallback(async () => {
    setSaving(true);
    try {
      const values = await form.validateFields();
      const [start, end] = values.window ?? [];
      const saved = await saveUpgradeAutoSettings({
        enabled: values.enabled,
        window_start: start?.format(WINDOW_FORMAT) ?? DEFAULT_WINDOW[0],
        window_end: end?.format(WINDOW_FORMAT) ?? DEFAULT_WINDOW[1],
      });
      applyConfig(saved);
      message.success("闲时自动更新设置已保存");
    } catch (err) {
      // 表单校验失败由控件自行提示，这里只上报接口异常
      if (err && typeof err === "object" && "errorFields" in err) {
        return;
      }
      message.error(reportError(err, "保存闲时自动更新设置失败"));
    } finally {
      setSaving(false);
    }
  }, [applyConfig, form]);

  return (
    <section className="upgrade-pane">
      <div className="upgrade-pane-head">
        <span className="upgrade-pane-title">闲时自动更新</span>
        <Button type="primary" loading={saving} onClick={() => void save()}>
          保存
        </Button>
      </div>
      <Form form={form} layout="vertical" disabled={loading}>
        <Form.Item
          name="enabled"
          valuePropName="checked"
          label="启用闲时自动更新"
          extra="仅 Linux 二进制部署支持自动替换重启；升级失败可到下方回滚面板切回上一版本"
        >
          <Switch />
        </Form.Item>
        {enabled && (
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
            message="启用后将在检测窗口内自动应用更新：发现新版本即下载升级包并替换重启，期间面板会短暂不可用。"
          />
        )}
        <Form.Item
          name="window"
          label="检测时间窗"
          extra="窗口内每 15 分钟检测一次新版本；终点早于起点表示跨午夜窗口（如 22:00-06:00），默认 00:00-06:00"
          rules={[{ required: true, message: "请选择检测时间窗" }]}
        >
          <TimePicker.RangePicker
            format={WINDOW_FORMAT}
            minuteStep={30}
            allowClear={false}
            order={false}
            style={{ width: 260 }}
          />
        </Form.Item>
      </Form>
    </section>
  );
}
