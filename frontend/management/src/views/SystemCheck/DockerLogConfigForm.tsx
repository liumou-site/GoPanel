/** Docker 容器日志上限表单：复用 daemon.json 配置接口，保存后可一键安全重启 */

import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Form,
  InputNumber,
  Select,
  Space,
  Spin,
  Typography,
  message,
} from "antd";
import {
  getDockerDaemonConfig,
  restartDockerDaemon,
  updateDockerDaemonConfig,
} from "@/api/container_daemon";
import type { DockerDaemonConfig } from "@/types/container/daemon_config";
import { reportError } from "@/utils/error";

const { Text } = Typography;

interface Props {
  onDone: () => void;
  onCancel: () => void;
}

export default function DockerLogConfigForm({ onDone, onCancel }: Props) {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [restarting, setRestarting] = useState(false);
  const [cfg, setCfg] = useState<DockerDaemonConfig | null>(null);
  const [saved, setSaved] = useState(false);
  const [maxSize, setMaxSize] = useState("100m");
  const [maxFile, setMaxFile] = useState(3);

  useEffect(() => {
    setLoading(true);
    getDockerDaemonConfig()
      .then((data) => {
        setCfg(data);
        setMaxSize(data["log-max-size"] || "100m");
        setMaxFile(data["log-max-file"] || 3);
      })
      .catch((e) => message.error(reportError(e, "读取 Docker 配置失败")))
      .finally(() => setLoading(false));
  }, []);

  const save = async () => {
    if (!cfg) return;
    setSaving(true);
    try {
      // PUT 是全量口径：带着 GET 回来的原对象只改日志两个字段，其余原样保留
      await updateDockerDaemonConfig({
        ...cfg,
        "log-max-size": maxSize,
        "log-max-file": maxFile,
      });
      message.success("已写入 daemon.json，重启 Docker 后生效");
      setSaved(true);
    } catch (e) {
      message.error(reportError(e, "保存 Docker 配置失败"));
    } finally {
      setSaving(false);
    }
  };

  const restart = async () => {
    setRestarting(true);
    try {
      await restartDockerDaemon("确认重启");
      message.success("Docker 已安全重启，日志上限生效");
      onDone();
      onCancel();
    } catch (e) {
      message.error(reportError(e, "重启 Docker 失败"));
    } finally {
      setRestarting(false);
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
      <Alert
        type="warning"
        showIcon
        title="日志上限仅对新建容器生效，存量容器需重建后才轮转"
      />
      <Form layout="vertical">
        <Form.Item label="单容器日志上限（max-size）" required>
          <Select
            options={[
              { value: "10m", label: "10m" },
              { value: "50m", label: "50m" },
              { value: "100m", label: "100m" },
              { value: "200m", label: "200m" },
              { value: "500m", label: "500m" },
            ]}
            value={maxSize}
            onChange={setMaxSize}
          />
        </Form.Item>
        <Form.Item label="保留文件个数（max-file）">
          <InputNumber
            min={1}
            max={10}
            value={maxFile}
            onChange={(v) => setMaxFile(v || 3)}
          />
        </Form.Item>
      </Form>
      <Text type="secondary" style={{ fontSize: 12 }}>
        对应 daemon.json 的 log-opts（max-size={maxSize}，max-file={maxFile}）；
        保存走全量合并口径，不影响其他配置项。
      </Text>
      <Space style={{ justifyContent: "flex-end", width: "100%" }}>
        {saved ? (
          <>
            <Button onClick={onCancel}>稍后重启</Button>
            <Button
              type="primary"
              loading={restarting}
              onClick={() => void restart()}
            >
              立即安全重启 Docker
            </Button>
          </>
        ) : (
          <>
            <Button onClick={onCancel}>取消</Button>
            <Button type="primary" loading={saving} onClick={() => void save()}>
              保存配置
            </Button>
          </>
        )}
      </Space>
    </Space>
  );
}
