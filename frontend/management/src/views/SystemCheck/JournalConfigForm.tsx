/** journald 日志上限表单：预填当前生效值，保存即写 drop-in 并重启生效 */

import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Checkbox,
  Form,
  Select,
  Space,
  Spin,
  Typography,
  message,
} from "antd";
import { getJournalConfig, saveJournalConfig } from "@/api/system";
import type { JournalConfig } from "@/types/system/response";
import { reportError } from "@/utils/error";

const { Text } = Typography;

/** 表单动作回调：保存成功回传 onDone（父组件触发重新体检），onCancel 关弹窗 */
export interface ConfigFormActionProps {
  onDone: () => void;
  onCancel: () => void;
}

/** journald 上限的预设档位（覆盖典型场景，免去手写非法值的校验往返） */
const JOURNAL_SIZE_OPTIONS = [
  { value: "512M", label: "512M" },
  { value: "1G", label: "1G" },
  { value: "2G", label: "2G" },
  { value: "5G", label: "5G" },
  { value: "10G", label: "10G" },
  { value: "20G", label: "20G" },
  { value: "infinity", label: "infinity（不设上限）" },
];

/** 保留空间的预设档位（清空 = 不配置） */
const KEEP_FREE_OPTIONS = [
  { value: "512M", label: "512M" },
  { value: "1G", label: "1G" },
  { value: "2G", label: "2G" },
  { value: "5G", label: "5G" },
];

export default function JournalConfigForm({
  onDone,
  onCancel,
}: ConfigFormActionProps) {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [info, setInfo] = useState<JournalConfig | null>(null);
  const [maxUse, setMaxUse] = useState("1G");
  const [keepFree, setKeepFree] = useState<string | undefined>("1G");
  const [vacuum, setVacuum] = useState(true);

  useEffect(() => {
    setLoading(true);
    getJournalConfig()
      .then((cfg) => {
        setInfo(cfg);
        // 预填当前生效值；未配置时给 1G（与体检建议一致）而不是留空逼用户想数字
        setMaxUse(cfg.system_max_use || "1G");
        setKeepFree(cfg.system_keep_free || undefined);
      })
      .catch((e) => message.error(reportError(e, "读取日志配置失败")))
      .finally(() => setLoading(false));
  }, []);

  const save = async () => {
    setSaving(true);
    try {
      await saveJournalConfig({
        system_max_use: maxUse,
        system_keep_free: keepFree ?? "",
        vacuum,
      });
      message.success("日志上限已写入并生效");
      onDone();
      onCancel();
    } catch (e) {
      message.error(reportError(e, "保存日志配置失败"));
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div style={{ textAlign: "center", padding: 32 }}>
        <Spin />
      </div>
    );
  }

  return (
    <Space orientation="vertical" size={12} style={{ width: "100%" }}>
      {info ? (
        <Alert
          type="info"
          showIcon
          title={`当前占用：${info.usage || "未测得"}${
            info.dir
              ? `（${info.dir}${info.volatile ? "，易失目录" : ""}）`
              : ""
          }${info.system_max_use ? `，生效上限 ${info.system_max_use}` : "，未配置上限"}`}
          description={`生效值来自 ${info.conf_file || "发行版默认策略"}${
            info.managed ? "（面板托管）" : ""
          }`}
        />
      ) : null}
      <Form layout="vertical">
        <Form.Item label="日志体积上限（SystemMaxUse）" required>
          <Select
            options={JOURNAL_SIZE_OPTIONS}
            value={maxUse}
            onChange={setMaxUse}
          />
        </Form.Item>
        <Form.Item label="磁盘最小保留空间（SystemKeepFree，可留空）">
          <Select
            options={KEEP_FREE_OPTIONS}
            value={keepFree}
            onChange={setKeepFree}
            allowClear
            placeholder="不配置（使用发行版默认）"
          />
        </Form.Item>
        <Form.Item>
          <Checkbox
            checked={vacuum}
            onChange={(e) => setVacuum(e.target.checked)}
          >
            保存后立即按新上限清理历史日志
          </Checkbox>
        </Form.Item>
      </Form>
      <Text type="secondary" style={{ fontSize: 12 }}>
        写入
        /etc/systemd/journald.conf.d/gopanel.conf（drop-in，不动发行版主配置）并重启
        systemd-journald 生效；删除该文件即可恢复默认策略。
      </Text>
      <Space style={{ justifyContent: "flex-end", width: "100%" }}>
        <Button onClick={onCancel}>取消</Button>
        <Button type="primary" loading={saving} onClick={() => void save()}>
          保存并生效
        </Button>
      </Space>
    </Space>
  );
}
