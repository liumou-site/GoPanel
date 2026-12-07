/**
 * 登录方式与 root 登录权限标签页
 *
 * 解析 sshd_config 的 PasswordAuthentication / PermitRootLogin / PubkeyAuthentication：
 * - 全局登录方式：允许密码登录 / 仅密钥登录（写入 PasswordAuthentication）
 * - root 登录权限：禁止登录 / 仅密钥登录 / 允许密码登录
 *
 * root 档位必须落在全局登录方式允许的子集内：全局仅密钥时，root 不能开启密码登录；
 * 后端会同时校验，前端通过禁用选项和提示提前暴露约束。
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
import {
  getSSHLoginMode,
  getSSHRootLogin,
  setSSHLoginMode,
  setSSHRootLogin,
} from "@/api/ssh";
import type {
  SSHEnvironment,
  SSHLoginMode,
  SSHLoginModeInfo,
  SSHRootLogin,
} from "@/types/ssh/response";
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
  const [global, setGlobal] = useState<SSHLoginModeInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [savingRoot, setSavingRoot] = useState(false);
  const [savingGlobal, setSavingGlobal] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [rootInfo, globalInfo] = await Promise.all([
        getSSHRootLogin(),
        getSSHLoginMode(),
      ]);
      setInfo(rootInfo);
      setGlobal(globalInfo);
    } catch (err) {
      message.error(reportError(err, "读取登录配置失败"));
      setInfo(null);
      setGlobal(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const saveGlobal = async (value: SSHLoginMode) => {
    setSavingGlobal(true);
    try {
      const res = await setSSHLoginMode(value);
      const suffix = res.root_adjusted
        ? `；root 已同步调整为「${res.root_label || res.root_value}」`
        : "";
      message.success(`全局登录方式已设置为「${res.label || value}」${suffix}`);
      await load();
      onChanged?.("reload");
    } catch (err) {
      message.error(reportError(err, "设置全局登录方式失败"));
    } finally {
      setSavingGlobal(false);
    }
  };

  const saveRoot = async (value: string) => {
    setSavingRoot(true);
    try {
      const res = await setSSHRootLogin(value);
      message.success(`已设置为「${res.label || value}」`);
      await load();
      onChanged?.("reload");
    } catch (err) {
      message.error(reportError(err, "设置 root 登录权限失败"));
    } finally {
      setSavingRoot(false);
    }
  };

  const danger = info?.value !== "no";
  const disabledRootOption = info?.options.find((option) => option.disabled);

  return (
    <div>
      {info && danger && (
        <Alert
          type={info.inconsistent ? "error" : "warning"}
          showIcon
          className="ssh-alert"
          title={
            info.inconsistent
              ? "root 登录档位与全局登录方式冲突"
              : info.value === "yes"
                ? "当前允许 root 使用密码登录，易被暴力破解"
                : "当前允许使用密钥登录 root，如需更高安全性可改为「禁止登录」"
          }
          description={
            info.inconsistent
              ? "全局登录方式为「仅密钥登录」，root 不能保留「允许密码登录」。请在下方改为「禁止登录」或「仅密钥登录」。"
              : "建议：禁止 root 登录或仅允许密钥登录，并配合密钥管理与登录白名单使用。"
          }
        />
      )}

      <Card
        size="small"
        loading={loading}
        className="ssh-status-card"
        title="全局登录方式"
        extra={
          <Tag color={global?.mode === "key-only" ? "green" : "orange"}>
            {global?.label || "-"}
          </Tag>
        }
        style={{ marginBottom: 16 }}
      >
        <Descriptions column={2} size="small" style={{ marginBottom: 16 }}>
          <Descriptions.Item label="生效方式">
            <Tag color={global?.mode === "key-only" ? "green" : "orange"}>
              {global?.label || "-"}
            </Tag>
            {global && !global.explicit && (
              <Typography.Text type="secondary">
                （配置中未显式设置，按 OpenSSH 默认允许密码认证）
              </Typography.Text>
            )}
          </Descriptions.Item>
          <Descriptions.Item label="配置文件">
            <Typography.Text className="ssh-mono">
              {global?.config || env?.config_path || "-"}
            </Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label="密码认证">
            <Tag color={global?.password ? "orange" : "green"}>
              {global?.password ? "已启用" : "已禁用"}
            </Tag>
          </Descriptions.Item>
          <Descriptions.Item label="公钥认证">
            <Tag color={global?.public_key ? "green" : "red"}>
              {global?.public_key ? "已启用" : "已禁用"}
            </Tag>
          </Descriptions.Item>
        </Descriptions>
        <Radio.Group
          value={global?.mode}
          disabled={savingGlobal || loading || !env?.can_manage}
          onChange={(e) => saveGlobal(e.target.value as SSHLoginMode)}
          options={(global?.options || []).map((option) => ({
            value: option.value,
            label: option.label,
          }))}
          optionType="button"
        />
        <Typography.Paragraph
          type="secondary"
          style={{ marginTop: 12, marginBottom: 0 }}
        >
          全局选择「仅密钥登录」会写入 PasswordAuthentication no，并禁用 root
          的「允许密码登录」档位；如 root
          当前允许密码登录，会同步调整为仅密钥登录。
        </Typography.Paragraph>
      </Card>

      <Card
        size="small"
        loading={loading}
        className="ssh-status-card"
        title="root 登录权限"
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
          <Descriptions.Item label="全局登录方式">
            <Tag color={info?.global_mode === "key-only" ? "green" : "orange"}>
              {info?.global_label || "-"}
            </Tag>
            {info?.inconsistent && (
              <Typography.Text type="danger">
                （当前 root 档位超出允许范围）
              </Typography.Text>
            )}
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
          disabled={savingRoot || loading || !env?.can_manage}
          onChange={(e) => saveRoot(e.target.value as string)}
          options={(info?.options || []).map((option) => ({
            value: option.value,
            label: option.label,
            disabled: option.disabled,
          }))}
          optionType="button"
        />
        {disabledRootOption?.reason && (
          <Typography.Paragraph
            type="secondary"
            style={{ marginTop: 12, marginBottom: 0 }}
          >
            {disabledRootOption.reason}
          </Typography.Paragraph>
        )}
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
