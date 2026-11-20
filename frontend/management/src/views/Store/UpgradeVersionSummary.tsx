/** 更新弹窗的「版本摘要」区：当前实际版本 → 目标版本（含发布通道）、
 *  发布时间、该 tag 的发布说明与发布页入口。
 *
 *  预览取不到（加载失败 / 平台不可用）时回退到「→ 平台最新版本」，
 *  不阻断用户继续更新。 */
import { Alert, Descriptions, Skeleton, Tag, Typography } from "antd";
import type { StoreUpgradePreview } from "@/types/store/response";
import { formatDateTime } from "@/utils/format";
import { storeVersionText } from "@/utils/storeChannel";
import { isImageUpgrade, shortDigest } from "./storeUpgradeText";

const { Paragraph, Text } = Typography;

/** 发布通道标签颜色：正式版绿 / 预发布橙 / 开发版紫 */
function channelColor(channel?: string) {
  switch (channel) {
    case "prerelease":
      return "orange";
    case "dev":
      return "purple";
    default:
      return "green";
  }
}

/** 发布说明正文：纯文本 + 保留换行 + 最大高度滚动（不引 Markdown 依赖） */
function ReleaseNotes({ notes }: { notes: string }) {
  if (!notes.trim()) {
    return <Text type="secondary">该版本未提供发布说明</Text>;
  }
  return (
    <div
      style={{
        maxHeight: 220,
        overflow: "auto",
        padding: "8px 12px",
        borderRadius: 6,
        background: "var(--glass-bg-strong)",
        whiteSpace: "pre-wrap",
        wordBreak: "break-word",
        fontSize: 12,
        lineHeight: 1.6,
      }}
    >
      {notes}
    </div>
  );
}

export default function UpgradeVersionSummary({
  preview,
  fallbackVersion,
  fallbackTarget = "平台最新版本",
  loading,
}: {
  preview: StoreUpgradePreview | null; /** 预览结果（null=未取到） */
  fallbackVersion: string; /** 回退展示的当前版本（安装记录值） */
  fallbackTarget?: string; /** 预览失败时的目标文案：二进制=平台最新版本，Docker=最新镜像 */
  loading: boolean; /** 预览是否加载中 */
}) {
  if (loading) {
    return <Skeleton active paragraph={{ rows: 3 }} title={false} />;
  }
  if (!preview) {
    return (
      <Paragraph>
        <Text strong>版本：</Text>
        {storeVersionText(fallbackVersion) || "—"} → {fallbackTarget}
      </Paragraph>
    );
  }
  const hasTarget = !!preview.target_tag;
  const imageUpdate = isImageUpgrade(preview);
  return (
    <>
      <Descriptions column={1} size="small" style={{ marginBottom: 12 }}>
        <Descriptions.Item label="当前版本">
          <Text>{storeVersionText(preview.current_version) || "—"}</Text>
          {preview.current_version_source === "probe" ? (
            <Tag color="blue" style={{ marginLeft: 8 }}>
              实际运行
            </Tag>
          ) : null}
        </Descriptions.Item>
        <Descriptions.Item label={imageUpdate ? "镜像更新" : "目标版本"}>
          {imageUpdate ? (
            <>
              <Text strong>{preview.image_ref || "镜像有更新"}</Text>
              {preview.target_image_digest ? (
                <Text type="secondary" style={{ marginLeft: 8 }}>
                  {shortDigest(preview.current_image_digest)} →{" "}
                  {shortDigest(preview.target_image_digest)}
                </Text>
              ) : null}
            </>
          ) : hasTarget ? (
            <>
              <Text strong>{preview.target_tag}</Text>
              <Tag
                color={channelColor(preview.target_channel)}
                style={{ marginLeft: 8 }}
              >
                {preview.target_channel_label}
              </Tag>
            </>
          ) : (
            <Text type="secondary">暂无可用新版本</Text>
          )}
        </Descriptions.Item>
        {!imageUpdate && preview.target_published_at ? (
          <Descriptions.Item label="发布时间">
            {formatDateTime(preview.target_published_at)}
          </Descriptions.Item>
        ) : null}
      </Descriptions>
      {!imageUpdate && hasTarget ? (
        <Paragraph style={{ marginBottom: 12 }}>
          <Text strong>发布说明：</Text>
          {preview.release_url ? (
            <a
              href={preview.release_url}
              target="_blank"
              rel="noreferrer noopener"
              style={{ marginLeft: 8 }}
            >
              查看发布页
            </a>
          ) : null}
          <div style={{ marginTop: 8 }}>
            <ReleaseNotes notes={preview.release_notes} />
          </div>
        </Paragraph>
      ) : null}
      {preview.warning ? (
        <Alert
          type="warning"
          showIcon
          title={preview.warning}
          style={{ marginBottom: 12 }}
        />
      ) : null}
    </>
  );
}
