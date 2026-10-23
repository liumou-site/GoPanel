/**
 * 宿主机终端访问白名单说明
 *
 * 展示当前生效的配置文件路径、[terminal] allow_ips 名单与当前客户端 IP 的
 * 准入状态；0.0.0.0 / :: 等任意来源条目已被服务端忽略，接口返回时以
 * ignored_ips 告知并在此给出警告。白名单只能登录宿主机 shell 修改配置文件
 * 并重启面板生效，网页端与文件管理均不提供修改入口。接口不可达时降级为静态说明。
 */
import { useEffect, useState } from "react";
import { Alert, Space, Tag, Typography } from "antd";
import { fetchTerminalAccess } from "@/api/ssh_terminal";
import type { SSHTerminalAccess } from "@/types/ssh/terminal";

export default function TerminalAccessAlert({
  style,
  feature = "终端",
}: {
  style?: React.CSSProperties;
  /** 使用方功能名（远程桌面等共用同一份白名单时用于文案替换） */
  feature?: string;
}) {
  const [info, setInfo] = useState<SSHTerminalAccess | null>(null);

  useEffect(() => {
    let alive = true;
    fetchTerminalAccess()
      .then((res) => {
        if (alive) setInfo(res);
      })
      .catch(() => {
        // 未登录 / 接口异常时仅展示静态说明
      });
    return () => {
      alive = false;
    };
  }, []);

  const configFile = info?.config_file || "config.toml";
  // 安全码只覆盖宿主机终端这条链路（远程桌面等共用白名单但仅认 IP）
  const securityAvailable = !!info?.security_available;
  const message = info
    ? info.allowed
      ? info.ip_allowed
        ? `当前 IP ${info.client_ip} 已在终端白名单内，可打开${feature}`
        : `已通过安全码校验，可打开${feature}`
      : securityAvailable && info.security_code_set
        ? `当前 IP ${info.client_ip} 不在白名单内，输入安全码后仍可打开${feature}`
        : securityAvailable
          ? `当前 IP ${info.client_ip} 不在白名单内且未设置安全码，无法打开${feature}`
          : `当前 IP ${info.client_ip} 不在终端白名单内，无法打开${feature}`
    : `宿主机${feature}访问受 IP 白名单${securityAvailable ? "与安全码" : ""}管控`;

  return (
    <Alert
      type={info ? (info.allowed ? "success" : "warning") : "info"}
      showIcon
      style={style}
      message={message}
      description={
        <div>
          <Typography.Paragraph style={{ marginBottom: 8 }}>
            准入名单来自配置文件{" "}
            <Typography.Text code>{configFile}</Typography.Text> 的{" "}
            <Typography.Text code>[terminal] allow_ips</Typography.Text>{" "}
            参数（支持多个单 IP 与 CIDR 网段）：
            {info?.configured ? (
              <Space size={4} wrap style={{ marginLeft: 8 }}>
                {info.allow_ips.map((item) => (
                  <Tag key={item}>{item}</Tag>
                ))}
              </Space>
            ) : (
              <Tag color="warning" style={{ marginLeft: 8 }}>
                白名单未配置 —— 该通道不放行任何来源
              </Tag>
            )}
          </Typography.Paragraph>
          {securityAvailable ? (
            <Typography.Paragraph style={{ marginBottom: 8 }}>
              安全码通道：
              {info?.security_code_set ? (
                <Tag color="green" style={{ marginLeft: 8 }}>
                  已设置 —— 白名单外的来源可凭安全码访问
                </Tag>
              ) : (
                <Tag style={{ marginLeft: 8 }}>未设置 —— 仅白名单可用</Tag>
              )}
            </Typography.Paragraph>
          ) : null}
          {info?.ignored_ips?.length ? (
            <Typography.Paragraph type="warning" style={{ marginBottom: 8 }}>
              已忽略条目 {info.ignored_ips.join("、")}
              ：0.0.0.0 / :: 表示任意来源，不允许加入终端白名单，请改为具体 IP
              或网段。
            </Typography.Paragraph>
          ) : null}
          <pre
            style={{
              margin: "0 0 8px",
              padding: "8px 12px",
              // 玻璃表面色随主题（data-theme）明暗切换，避免暗色主题下白底刺眼
              background: "var(--glass-bg-strong)",
              border: "1px solid var(--glass-border)",
              color: "var(--text-1)",
              borderRadius: 6,
              fontSize: 12,
            }}
          >
            {'[terminal]\nallow_ips = ["192.168.1.10", "10.0.0.0/8"]'}
          </pre>
          <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
            白名单只能登录宿主机 shell 修改配置文件（保存后数秒内自动生效，
            无需重启），网页端与文件管理均不可修改该文件；
            {securityAvailable
              ? "安全码在下方「终端安全码」卡片设置，未设置时终端强制只走白名单。"
              : ""}
          </Typography.Paragraph>
        </div>
      }
    />
  );
}
