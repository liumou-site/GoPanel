/**
 * 已安装应用「应用信息」弹窗：点击卡片应用名称弹出。
 * 展示应用自身的元数据（名称 / 标识 / 分类 / 简介 / 版本 / 运行状态 /
 * 安装信息 / 工作目录），与「详情」按钮的安装记录详情（含编排文件）互补。
 */
import {
  Button,
  Descriptions,
  Modal,
  Space,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import {
  AppstoreOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  LinkOutlined,
} from "@ant-design/icons";
import type { StoreInstalledItem } from "@/types/store/response";
import { formatDateTime } from "@/utils/format";
import { storeVersionText } from "@/utils/storeChannel";
import { normalizeExternalURL } from "./storeLinks";
import { openWorkDirInFileManager } from "./workDirJump";
import {
  isImageUpgrade,
  shortDigest,
  upgradeBadgeText,
} from "./storeUpgradeText";

interface Props {
  /** 展示的应用（null 表示弹窗关闭） */
  item: StoreInstalledItem | null;
  onClose: () => void;
}

export default function InstalledInfoModal({ item, onClose }: Props) {
  const workDir = item?.work_dir_abs || item?.work_dir || "";
  // 「访问官网」优先取应用官网（website，官方产品站），其次 homepage（项目页 /
  // 文档站），最后退到源码仓库；按钮文案随来源变化，避免把仓库地址说成官网
  const homepage = normalizeExternalURL(item?.website || item?.homepage || "");
  const siteURL = homepage || normalizeExternalURL(item?.repository || "");
  const siteLabel = homepage ? "访问官网" : "访问项目主页";
  return (
    <Modal
      open={!!item}
      title="应用信息"
      width={640}
      footer={null}
      onCancel={onClose}
      destroyOnHidden
    >
      {item && (
        <>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 12,
              marginBottom: 16,
            }}
          >
            {item.icon ? (
              <img
                src={item.icon}
                alt={item.app_name || item.ident}
                style={{
                  width: 44,
                  height: 44,
                  borderRadius: 8,
                  objectFit: "contain",
                }}
              />
            ) : (
              <div
                style={{
                  width: 44,
                  height: 44,
                  borderRadius: 8,
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  background: "var(--glass-bg-strong)",
                  fontSize: 22,
                }}
              >
                <AppstoreOutlined />
              </div>
            )}
            <Typography.Title level={4} style={{ margin: 0 }}>
              {item.app_name || item.ident}
            </Typography.Title>
            {item.upgradable ? (
              <>
                <Tag color="orange">{upgradeBadgeText(item)}</Tag>
                {!isImageUpgrade(item) && item.target_channel_label ? (
                  <Tag
                    color={
                      item.target_channel === "prerelease"
                        ? "orange"
                        : item.target_channel === "dev"
                          ? "purple"
                          : "green"
                    }
                  >
                    {item.target_channel_label}
                  </Tag>
                ) : null}
              </>
            ) : null}
            {siteURL ? (
              <Button
                size="small"
                type="primary"
                ghost
                icon={homepage ? <GlobalOutlined /> : <LinkOutlined />}
                href={siteURL}
                target="_blank"
                rel="noreferrer noopener"
                title={`${siteLabel}：${siteURL}`}
                style={{ marginLeft: "auto" }}
              >
                {siteLabel}
              </Button>
            ) : null}
          </div>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="应用名称">
              {item.app_name || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="应用标识">
              <Typography.Text copyable={{ text: item.ident }}>
                {item.ident}
              </Typography.Text>
            </Descriptions.Item>
            <Descriptions.Item label="分类">
              {item.category || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="版本">
              {storeVersionText(item.current_version || item.version) || "-"}
              {item.current_version_source === "probe" ? (
                <Tag color="blue" style={{ marginLeft: 6 }}>
                  实际运行
                </Tag>
              ) : null}
              {item.upgradable && isImageUpgrade(item) ? (
                <div style={{ marginTop: 4 }}>
                  <Typography.Text type="secondary">
                    镜像 {item.image_ref} 有更新
                    {item.target_image_digest
                      ? `（${shortDigest(item.current_image_digest)} → ${shortDigest(
                          item.target_image_digest,
                        )}）`
                      : ""}
                  </Typography.Text>
                </div>
              ) : item.upgradable && item.target_tag ? (
                <div style={{ marginTop: 4 }}>
                  <Typography.Text type="secondary">
                    可升级至 {item.target_tag}
                  </Typography.Text>
                  {item.target_channel_label ? (
                    <Tag style={{ marginLeft: 6 }}>
                      {item.target_channel_label}
                    </Tag>
                  ) : null}
                  {item.target_published_at ? (
                    <Typography.Text type="secondary">
                      （发布于 {formatDateTime(item.target_published_at)}）
                    </Typography.Text>
                  ) : null}
                </div>
              ) : null}
            </Descriptions.Item>
            <Descriptions.Item label="作者">
              {item.author ? (
                item.author_url ? (
                  <a
                    href={item.author_url}
                    target="_blank"
                    rel="noreferrer noopener"
                  >
                    {item.author}
                  </a>
                ) : (
                  item.author
                )
              ) : (
                "-"
              )}
            </Descriptions.Item>
            <Descriptions.Item label="发布者">
              {item.publisher ? (
                item.publisher_url ? (
                  <a
                    href={item.publisher_url}
                    target="_blank"
                    rel="noreferrer noopener"
                  >
                    {item.publisher}
                  </a>
                ) : (
                  item.publisher
                )
              ) : (
                "-"
              )}
            </Descriptions.Item>
            <Descriptions.Item label="所属仓库">
              {item.repo_key || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="安装时间">
              {item.installed_at ? formatDateTime(item.installed_at) : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="安装人" span={2}>
              {item.installed_by || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="工作目录" span={2}>
              <Space size={8} wrap>
                <Typography.Text copyable={{ text: workDir }}>
                  {workDir || "-"}
                </Typography.Text>
                {workDir ? (
                  <Tooltip title="在文件管理中打开该目录">
                    <Button
                      size="small"
                      type="link"
                      icon={<FolderOpenOutlined />}
                      onClick={() => openWorkDirInFileManager(workDir)}
                    >
                      打开目录
                    </Button>
                  </Tooltip>
                ) : null}
              </Space>
            </Descriptions.Item>
            <Descriptions.Item label="简介" span={2}>
              {item.summary || "-"}
            </Descriptions.Item>
          </Descriptions>
        </>
      )}
    </Modal>
  );
}
