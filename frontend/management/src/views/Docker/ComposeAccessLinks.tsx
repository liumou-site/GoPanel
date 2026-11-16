/**
 * 编排项目访问地址条：展示 compose 中映射到宿主机的 http/https 端口跳转链接。
 *
 * 仅用于非商店编排：商店应用在应用卡片侧已有访问地址；这里解析后端
 * /compose_ports 返回的端口（已过滤 UDP / 随机宿主端口），按系统设置的访问地址拼接。
 */
import { LinkOutlined } from "@ant-design/icons";
import { Space, Tag } from "antd";
import type { DockerComposePortLink } from "@/api/docker_compose";
import { buildPortAccessURL } from "@/utils/accessUrl";

interface Props {
  /** 宿主机映射端口列表（后端解析 compose YAML 结果） */
  ports: DockerComposePortLink[];
  /** 系统设置中的访问地址（空则回退当前页面主机） */
  accessAddress: string;
}

export default function ComposeAccessLinks({ ports, accessAddress }: Props) {
  if (ports.length === 0) return null;
  return (
    <Space
      wrap
      style={{
        padding: "8px 12px",
        background: "rgb(var(--glass-rgb) / 0.55)",
        borderRadius: 6,
      }}
    >
      <Space size={4}>
        <LinkOutlined />
        <span style={{ fontSize: 12, color: "var(--text-2)" }}>访问地址</span>
      </Space>
      {ports.map((p) => {
        const url = buildPortAccessURL(accessAddress, p.host_port, p.type);
        if (!url) return null;
        return (
          <a
            key={`${p.service}-${p.host_port}`}
            href={url}
            target="_blank"
            rel="noreferrer noopener"
            title={`${p.service}：打开 ${url}`}
          >
            <Tag color={p.type === "https" ? "green" : "blue"}>
              {p.service}：{p.host_port}
            </Tag>
          </a>
        );
      })}
    </Space>
  );
}
