/**
 * 编排项目访问地址条：展示 compose 中映射到宿主机的 http/https 端口跳转链接，
 * 以及反向代理绑定的域名地址（商店应用的后端节点被站点绑定时由后端下发）。
 *
 * 端口来自后端 /compose_ports（已过滤 UDP / 随机宿主端口），按系统设置的
 * 访问地址拼接；域名地址直接使用站点域名（SSL 启用为 https）。
 *
 * 布局：紧凑单行，与容器表格的「刷新」按钮同处一行（不单独占用一整块区域）。
 */
import { LinkOutlined } from "@ant-design/icons";
import { Space, Tag } from "antd";
import type { DockerComposePortLink } from "@/api/container_compose";
import { buildPortAccessURL } from "@/utils/accessUrl";

interface Props {
  /** 宿主机映射端口列表（后端解析 compose YAML 结果） */
  ports: DockerComposePortLink[];
  /** 系统设置中的访问地址（空则回退当前页面主机） */
  accessAddress: string;
  /** 反向代理域名地址（商店应用后端节点被站点绑定时给出，可为空） */
  proxyUrls?: string[];
}

/** 紧凑标签样式：字号更小、去边框内边距，避免撑高行高 */
const linkTagStyle = { fontSize: 11, lineHeight: "16px", paddingInline: 6 };

export default function ComposeAccessLinks({
  ports,
  accessAddress,
  proxyUrls = [],
}: Props) {
  if (ports.length === 0 && proxyUrls.length === 0) return null;
  return (
    <Space size={4} wrap style={{ fontSize: 12 }}>
      <Space size={2}>
        <LinkOutlined style={{ fontSize: 11, color: "var(--text-2)" }} />
        <span style={{ fontSize: 12, color: "var(--text-2)" }}>访问地址</span>
      </Space>
      {proxyUrls.map((url) => (
        <a
          key={url}
          href={url}
          target="_blank"
          rel="noreferrer noopener"
          title={`通过反向代理打开 ${url}`}
        >
          {/* 域名访问：https 绿 / http 蓝，标签上去掉协议前缀便于阅读 */}
          <Tag
            color={url.startsWith("https://") ? "green" : "blue"}
            style={linkTagStyle}
          >
            域名：{url.replace(/^https?:\/\//, "")}
          </Tag>
        </a>
      ))}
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
            <Tag
              color={p.type === "https" ? "green" : "blue"}
              style={linkTagStyle}
            >
              {p.service}：{p.host_port}
            </Tag>
          </a>
        );
      })}
    </Space>
  );
}
