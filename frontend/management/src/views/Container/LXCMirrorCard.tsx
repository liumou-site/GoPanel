/** LXC 镜像源卡片：预置国内高校镜像站、自定义地址、连通性检测与保存。 */
import { Alert, AutoComplete, Button, Card, Space, Tag, message } from "antd";
import { CheckCircleOutlined, SaveOutlined } from "@ant-design/icons";
import { useEffect, useMemo, useState } from "react";
import { checkLXCMirror, saveLXCMirror } from "@/api/lxc_image";
import type {
  LXCMirrorCheckResult,
  LXCMirrorSettings,
} from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";

export default function LXCMirrorCard({
  settings,
  onSaved,
}: {
  settings: LXCMirrorSettings | null;
  onSaved: (next: LXCMirrorSettings) => void;
}) {
  const [draft, setDraft] = useState("");
  const [checking, setChecking] = useState(false);
  const [saving, setSaving] = useState(false);
  const [result, setResult] = useState<LXCMirrorCheckResult | null>(null);
  useEffect(() => setDraft(settings?.mirror || ""), [settings?.mirror]);

  const options = useMemo(
    () =>
      (settings?.presets || []).map((preset) => ({
        value: preset.url,
        label: (
          <Space>
            <Tag color="blue">{preset.label}</Tag>
            <span>{preset.url}</span>
          </Space>
        ),
      })),
    [settings?.presets],
  );

  const check = async () => {
    if (!draft.trim()) {
      message.warning("请先填写镜像站地址");
      return;
    }
    setChecking(true);
    try {
      const res = await checkLXCMirror(draft.trim());
      setResult(res);
      if (res.reachable) {
        message.success(
          `镜像站可用：${res.images} 个镜像，${res.latency_ms}ms`,
        );
      } else {
        message.error(res.message || "镜像站不可达");
      }
    } catch (err) {
      message.error(reportError(err, "检测 LXC 镜像站失败"));
    } finally {
      setChecking(false);
    }
  };

  const save = async () => {
    if (!draft.trim()) {
      message.warning("请先填写镜像站地址");
      return;
    }
    setSaving(true);
    try {
      const next = await saveLXCMirror(draft.trim());
      onSaved(next);
      message.success("LXC 镜像源已保存");
    } catch (err) {
      message.error(reportError(err, "保存 LXC 镜像源失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card
      size="small"
      title="镜像加速"
      extra={
        settings?.updated_at ? (
          <span className="text-secondary">已保存</span>
        ) : (
          <Tag>默认 {settings?.default}</Tag>
        )
      }
      style={{ marginBottom: 16 }}
    >
      <Space.Compact style={{ width: "100%" }}>
        <AutoComplete
          style={{ flex: 1 }}
          value={draft}
          onChange={setDraft}
          options={options}
          placeholder="https://mirrors.sdu.edu.cn/lxc-images"
        />
        <Button
          icon={<CheckCircleOutlined />}
          loading={checking}
          onClick={() => void check()}
        >
          测连通
        </Button>
        <Button
          type="primary"
          icon={<SaveOutlined />}
          loading={saving}
          onClick={() => void save()}
        >
          保存
        </Button>
      </Space.Compact>
      <div className="text-secondary" style={{ marginTop: 8 }}>
        仅作用于面板发起的 LXC 镜像拉取与容器创建，不修改宿主机的 lxc
        配置。可选国内高校镜像：
        {(settings?.presets || []).map((preset) => preset.label).join(" / ") ||
          "加载中"}
      </div>
      {result ? (
        <Alert
          style={{ marginTop: 12 }}
          type={result.reachable ? "success" : "error"}
          showIcon
          title={
            result.reachable
              ? `镜像站可用，共 ${result.images} 个镜像`
              : result.message || "镜像站不可达"
          }
          description={`${result.mirror} · ${result.latency_ms}ms`}
        />
      ) : null}
    </Card>
  );
}
