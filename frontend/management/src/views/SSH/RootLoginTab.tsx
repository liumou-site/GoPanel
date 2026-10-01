/**
 * root 登录权限标签页
 *
 * 解析 sshd_config 的 PermitRootLogin / PasswordAuthentication，
 * 提供「禁止登录 / 仅密钥登录 / 允许密码登录」三档一键切换，
 * 写入前自动备份为 sshd_config.gopanel.bak。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Popconfirm,
  Radio,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { getSSHRootLogin, setSSHRootLogin } from "@/api/ssh";
import type { SSHEnvironment, SSHRootLogin } from "@/types/ssh/response";
import { reportError } from "@/utils/error";
import "./ssh.css";

interface Props {
  env: SSHEnvironment | null; /** SSH 运行环境信息（必填） */
  onChanged?: (
    action: "reload" | "restart",
  ) => void; /** 配置变更后回调（可选，通知父组件重载/重启） */
}

export default function RootLoginTab({ env, onChanged }: Props) {
  const [info, setInfo] = useState<SSHRootLogin | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setInfo(await getSSHRootLogin());
    } catch (err) {
      message.error(reportError(err, "读取 root 登录配置失败"));
      setInfo(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const save = async (value: string) => {
    setSaving(true);
    try {
      const res = await setSSHRootLogin(value);
      message.success(`已设置为「${res.label || value}」`);
      await load();
      onChanged?.("reload");
    } catch (err) {
      message.error(reportError(err, "设置失败"));
    } finally {
      setSaving(false);
    }
  };

  const danger = info?.value !== "no";

  return (
    <div>
      {info && danger && (
        <Alert
          type="warning"
          showIcon
          className="ssh-alert"
          message={
            info.value === "yes"
              ? "当前允许 root 使用密码登录，易被暴力破解"
              : "当前允许使用密钥登录 root，如需更高安全性可改为「禁止登录」"
          }
          description="建议：禁止 root 登录或仅允许密钥登录，并配合密钥管理与登录白名单使用。"
        />
      )}
      <Card
        size="small"
        loading={loading}
        className="ssh-status-card"
        extra={
          <Space>
            <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
              刷新
            </Button>
            <Popconfirm
              title="重载 SSH 服务？"
              description="重载后新配置立即生效，已建立的连接不受影响"
              onConfirm={() => onChanged?.("reload")}
              disabled={!env?.can_restart}
            >
              <Button disabled={!env?.can_restart}>重载服务</Button>
            </Popconfirm>
          </Space>
        }
      >
        <Descriptions column={2} size="small" style={{ marginBottom: 16 }}>
          <Descriptions.Item label="生效档位">
            <Tag color={info?.value === "no" ? "green" : "orange"}>
              {info?.label || "-"}
            </Tag>
            {info && !info.explicit && (
              <Typography.Text type="secondary">
                （配置中未显式设置，按默认值处理）
              </Typography.Text>
            )}
          </Descriptions.Item>
          <Descriptions.Item label="配置文件">
            <Typography.Text className="ssh-mono">
              {info?.config || env?.config_path || "-"}
            </Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label="密码认证">
            <Tag color={info?.password ? "orange" : "green"}>
              {info?.password ? "已启用" : "已禁用"}
            </Tag>
          </Descriptions.Item>
          <Descriptions.Item label="公钥认证">
            <Tag color={info?.public_key ? "green" : "red"}>
              {info?.public_key ? "已启用" : "已禁用"}
            </Tag>
          </Descriptions.Item>
        </Descriptions>
        <Radio.Group
          value={info?.value}
          disabled={saving || !env?.can_manage}
          onChange={(e) => save(e.target.value as string)}
          options={(info?.options || []).map((o) => ({
            value: o.value,
            label: o.label,
          }))}
          optionType="button"
        />
        <Typography.Paragraph
          type="secondary"
          style={{ marginTop: 12, marginBottom: 0 }}
        >
          修改会写入 sshd_config 并自动备份为
          sshd_config.gopanel.bak；档位变更不会影响已建立的 SSH 连接。
        </Typography.Paragraph>
      </Card>
    </div>
  );
}
