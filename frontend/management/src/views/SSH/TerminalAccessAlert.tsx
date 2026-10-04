/**
 * 宿主机终端访问白名单说明
 *
 * 展示当前生效的配置文件路径、[terminal] allow_ips 名单与当前客户端 IP 的
 * 准入状态；白名单只能登录宿主机 shell 修改配置文件并重启面板生效，
 * 网页端与文件管理均不提供修改入口。接口不可达时降级为静态说明。
 */
import { useEffect, useState } from "react";
import { Alert, Space, Tag, Typography } from "antd";
import { fetchTerminalAccess } from "@/api/ssh";
import type { SSHTerminalAccess } from "@/types/ssh/response";

export default function TerminalAccessAlert({
  style,
}: {
  style?: React.CSSProperties;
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
  const message = info
    ? info.allowed
      ? `当前 IP ${info.client_ip} 已在终端白名单内，可打开终端`
      : `当前 IP ${info.client_ip} 不在终端白名单内，无法打开终端`
    : "宿主机终端访问受 IP 白名单管控";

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
                未配置 —— 终端拒绝所有来源
              </Tag>
            )}
          </Typography.Paragraph>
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
            白名单只能登录宿主机 shell
            修改配置文件并重启面板生效；网页端与文件管理均不可修改该文件。
          </Typography.Paragraph>
        </div>
      }
    />
  );
}
