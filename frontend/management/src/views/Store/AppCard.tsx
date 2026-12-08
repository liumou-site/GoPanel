/** 商店应用卡片 */
import { Button, Card, Space, Tag, Typography } from "antd";
import {
  CloudDownloadOutlined,
  CheckCircleOutlined,
  DownloadOutlined,
  ShopOutlined,
} from "@ant-design/icons";
import type { ReactNode } from "react";
import type { StoreAppItem } from "@/types/store/response";
import { formatRelativeTime } from "@/utils/format";
import { normalizeExternalURL } from "./storeLinks";
import AppMetaLine from "./AppMetaLine";
import {
  storeArchText,
  storeChannelColor,
  storeChannelLabel,
  storeVersionText,
} from "@/utils/storeChannel";

/**
 * 发布者与商店标签是否重复（同一来源的两个标识只显示一个）。
 * 判定：完全相同 / 互相包含 / 共同前缀 ≥4 字符（如「GoPanel 中心商店」
 * 与「GoPanel 商店」共享品牌前缀），避免名称区出现两个商店标签。
 */
function isSameSource(a: string, b: string): boolean {
  const x = a.trim().toLowerCase();
  const y = b.trim().toLowerCase();
  if (!x || !y) return true;
  if (x === y || x.includes(y) || y.includes(x)) return true;
  let i = 0;
  while (i < x.length && i < y.length && x[i] === y[i]) i++;
  return i >= 4;
}

export default function AppCard({
  app,
  onDetail,
  onInstall,
  extraAction,
}: {
  app: StoreAppItem;
  onDetail: (app: StoreAppItem) => void;
  onInstall: (app: StoreAppItem) => void;
  /** 额外动作（如离线应用的「删除」），追加在安装按钮旁；点击不会触发卡片详情 */
  extraAction?: ReactNode;
}) {
  const tags = (app.tags || "").split(",").filter(Boolean);
  const channels = (app.channels || "").split(",").filter(Boolean);
  const channelLabel = app.channel_label || storeChannelLabel(app.channel);
  const archText = storeArchText(app);
  const updatedText = formatRelativeTime(app.updated_at);
  // 卡片版本优先平台返回的最新 tag；快照缺失时回退清单注册版本（兜底）。
  const displayVersion = storeVersionText(app.latest_version || app.version);
  const versionTitle = app.latest_version
    ? "平台返回的最新版本；安装时可选择其他版本"
    : "商店清单声明的版本（平台版本暂不可用，作为兜底）";
  const publisher = (app.publisher || "").trim();
  const publisherURL = normalizeExternalURL(app.publisher_url);
  // 商店标签：name 为空或与 key 相同时只显示一次，避免 official/official 式重复
  const repoLabel = (app.repo_name || "").trim() || app.repo_key;
  const repoTagText =
    repoLabel && repoLabel !== app.repo_key
      ? `${repoLabel}/${app.repo_key}`
      : app.repo_key;
  // 发布者与商店同源（如官方商店应用的 publisher 就是商店名）时不再重复渲染
  const showPublisher = publisher !== "" && !isSameSource(publisher, repoLabel);
  return (
    <Card
      size="small"
      className="store-app-card"
      hoverable
      onClick={() => onDetail(app)}
      cover={
        <div className="store-app-cover">
          {app.icon ? (
            <img
              src={app.icon}
              alt={app.name}
              onError={(e) => {
                (e.target as HTMLImageElement).style.display = "none";
              }}
            />
          ) : null}
          <span className="store-app-name">{app.name}</span>
          {/* 仓库标签：商店名 + 唯一 key（同名时只显示一次），区分同名应用来自哪个商店 */}
          <Tag
            className="store-app-repo"
            title={`所属商店：${repoLabel}（唯一 key：${app.repo_key}）`}
            onClick={(e) => e.stopPropagation()}
          >
            {repoTagText}
          </Tag>
          {showPublisher ? (
            publisherURL ? (
              <a
                className="store-app-publisher"
                href={publisherURL}
                target="_blank"
                rel="noreferrer noopener"
                title={`打开发布者主页：${publisherURL}`}
                onClick={(e) => e.stopPropagation()}
              >
                <ShopOutlined />
                <span className="store-app-publisher-name">{publisher}</span>
              </a>
            ) : (
              <span className="store-app-publisher" title={publisher}>
                <ShopOutlined />
                <span className="store-app-publisher-name">{publisher}</span>
              </span>
            )
          ) : null}
        </div>
      }
      actions={[
        <Button
          key="install"
          type="link"
          icon={
            app.installed ? <CheckCircleOutlined /> : <CloudDownloadOutlined />
          }
          onClick={(e) => {
            e.stopPropagation();
            onInstall(app);
          }}
        >
          {app.installed ? "重新配置" : "安装"}
        </Button>,
        ...(extraAction
          ? [
              <span key="extra" onClick={(e) => e.stopPropagation()}>
                {extraAction}
              </span>,
            ]
          : []),
      ]}
    >
      <Typography.Paragraph
        className="store-app-summary"
        ellipsis={{ rows: 2, tooltip: app.summary }}
      >
        {app.summary || app.description || "暂无简介"}
      </Typography.Paragraph>
      <Space size={4} wrap>
        <Tag color="blue">{app.category}</Tag>
        {/* 类型标签：多类型应用逐一展示全部部署形态 */}
        {(app.types && app.types.length > 0 ? app.types : [app.type]).map(
          (t) =>
            t === "binary" ? (
              <Tag color="purple" key="binary">
                二进制
              </Tag>
            ) : t === "package" ? (
              <Tag color="gold" key="package">
                原生包
              </Tag>
            ) : (
              <Tag color="cyan" key="docker">
                容器
              </Tag>
            ),
        )}
        {displayVersion ? (
          <Tag title={versionTitle}>{displayVersion}</Tag>
        ) : null}
        {app.open_source === "on" ? <Tag color="geekblue">开源</Tag> : null}
        <Tag color={storeChannelColor(app.channel)}>
          {channelLabel}
          {channels.length > 1 ? ` · ${channels.length} 档` : ""}
        </Tag>
        {/* 安装次数：来自统计端，未接统计端时为 0 不展示 */}
        {app.install_count > 0 ? (
          <Tag
            color="gold"
            icon={<DownloadOutlined />}
            title={`全网安装次数：${app.install_count}（来自安装统计服务）`}
          >
            {app.install_count}
          </Tag>
        ) : null}
        {app.installed ? <Tag color="green">已安装</Tag> : null}
        {app.upgradable ? <Tag color="orange">可升级</Tag> : null}
        {tags.slice(0, 2).map((tag) => (
          <Tag key={tag}>{tag}</Tag>
        ))}
      </Space>
      <AppMetaLine app={app} />
      <Typography.Paragraph
        className="store-app-arch"
        type="secondary"
        ellipsis={{ rows: 1, tooltip: `架构：${archText}` }}
      >
        {`架构：${archText}`}
        {updatedText ? ` · ${updatedText}更新` : ""}
      </Typography.Paragraph>
    </Card>
  );
}
