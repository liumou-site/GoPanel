import { Alert, Tag, Typography } from "antd";

/** 滚动标签渠道提示：版本 tag 由渠道固定，不参与镜像渲染。 */
export function RollingTagNotice({
  rolling,
  channelLabel,
}: {
  rolling: string;
  channelLabel?: string;
}) {
  return (
    <div style={{ marginBottom: 16 }}>
      <div className="store-form-group">
        安装版本
        <Typography.Text
          type="secondary"
          style={{ fontWeight: 400, marginLeft: 8 }}
        >
          跟随{channelLabel || "当前"}渠道的滚动标签
        </Typography.Text>
      </div>
      <Tag color="purple">{rolling}</Tag>
      <Typography.Paragraph
        type="secondary"
        style={{ fontSize: 12, marginTop: 6, marginBottom: 0 }}
      >
        该版本类型的镜像标签固定为 {rolling}（滚动更新），不随平台版本 tag
        变化；需要按发布版本安装请切换到稳定版
      </Typography.Paragraph>
    </div>
  );
}

/** 版本列表拉取失败 / 为空时的提示，含令牌配置与自定义 tag 引导。 */
export function TagWarningAlert({
  hint,
  emptyHint,
  registeredVersion,
}: {
  hint: string;
  emptyHint: string;
  registeredVersion: string;
}) {
  return (
    <Alert
      type="warning"
      showIcon
      style={{ marginBottom: 8 }}
      title={hint || emptyHint}
      description={
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {hint.includes("令牌")
            ? "制品库镜像 tag 需要 CNB 访问令牌：可配置 GOPANEL_CNB_TOKEN 后重试；"
            : ""}
          {hint ? "切换镜像源或网络恢复后，可点击「刷新版本」重新获取；" : ""}
          也可直接输入自定义 tag 安装，不再强制使用应用注册版本
          {registeredVersion ? `（${registeredVersion}）` : ""}。
        </Typography.Text>
      }
    />
  );
}
