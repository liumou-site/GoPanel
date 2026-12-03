/** 镜像仓库连接定时检测设置。 */
import { Button, InputNumber, Space, Switch, Typography } from "antd";
import type { DockerRegistryCheckSettings } from "@/types/container/registry";

type Settings = Pick<
  DockerRegistryCheckSettings,
  "enabled" | "interval_minutes"
>;

interface Props {
  settings: Settings;
  saving: boolean;
  onChange: (next: Settings) => void;
  onSave: () => void;
}

export default function RegistryCheckSettings({
  settings,
  saving,
  onChange,
  onSave,
}: Props) {
  return (
    <div className="registry-check-settings">
      <Space wrap size={10}>
        <Typography.Text strong>连接定时检测</Typography.Text>
        <Switch
          checked={settings.enabled}
          onChange={(enabled) => onChange({ ...settings, enabled })}
        />
        <Typography.Text>每</Typography.Text>
        <InputNumber
          className="registry-check-interval"
          min={5}
          max={1440}
          value={settings.interval_minutes}
          onChange={(value) =>
            onChange({
              ...settings,
              interval_minutes:
                typeof value === "number" ? value : settings.interval_minutes,
            })
          }
          addonAfter="分钟"
        />
        <Typography.Text>检测一次</Typography.Text>
        <Button size="small" loading={saving} onClick={onSave}>
          保存
        </Button>
      </Space>
      <Typography.Text type="secondary" className="registry-check-hint">
        后台分别验证仓库网络访问与登录凭据，不会拉取镜像；保存后立即检测一轮，之后按周期执行。
      </Typography.Text>
    </div>
  );
}
