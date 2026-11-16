/**
 * 升级包下载进度（一键更新第 2 步）
 *
 * 只负责「正在下载」这一段：进度条 + 后端给的实时文案（含体积/百分比）。
 * 下载结束后的待重启提示与错误提示由弹窗按状态分支展示。
 */
import { Progress, Typography } from "antd";
import type { UpgradeInfo, UpgradeProgress } from "@/types/upgrade/response";

interface Props {
  info: UpgradeInfo | null; /** 版本信息（必填，null 表示未加载） */
  progress: UpgradeProgress | null; /** 下载进度（必填，null 表示尚未开始） */
}

export default function UpgradeDownload({ info, progress }: Props) {
  const percent = progress?.percent ?? 0;
  const tag = info?.latest_tag ? `Tag ${info.latest_tag}` : "升级包";

  return (
    <div>
      <Typography.Paragraph type="secondary">
        正在下载{tag}：下载完成后重启面板即可生效，重启前可继续使用当前版本。
      </Typography.Paragraph>
      <Progress percent={percent} status="active" />
      <Typography.Text type="secondary">
        {progress?.message || "正在连接发布服务器…"}
      </Typography.Text>
    </div>
  );
}
