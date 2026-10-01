/**
 * 检查更新弹窗 - 版本信息区块
 *
 * 展示当前/最新版本、检查状态、更新内容与下载进度。
 */
import { Alert, Progress, Tag, Typography } from "antd";
import type { UpgradeInfo, UpgradeProgress } from "@/types/upgrade/response";
import { buildTimeText } from "@/utils/upgrade";

/** 更新方式的中文说明 */
const METHOD_LABEL: Record<string, string> = {
  binary: "下载升级包并重启面板",
  docker: "拉取新镜像并重建容器",
  manual: "到发布页面手动下载",
};

interface Props {
  info: UpgradeInfo | null; /** 升级版本信息（必填，null 表示未加载） */
  loading: boolean; /** 检查更新中状态（必填） */
  downloading: boolean; /** 正在下载升级包（必填） */
  progress: UpgradeProgress | null; /** 下载进度信息（必填，null 表示无进度） */
}

export default function UpgradeVersionInfo({
  info,
  loading,
  downloading,
  progress,
}: Props) {
  const percent = progress?.percent ?? 0;

  return (
    <>
      <div>
        <Typography.Text type="secondary">当前版本：</Typography.Text>
        <Typography.Text>{info?.current_version || "--"}</Typography.Text>
        {info?.package ? (
          <Tag style={{ marginLeft: 8 }}>{info.package}</Tag>
        ) : null}
        {info?.method ? (
          <Tag color="blue">{METHOD_LABEL[info.method] ?? info.method}</Tag>
        ) : null}
      </div>

      <div>
        <Typography.Text type="secondary">最新版本：</Typography.Text>
        <Typography.Text strong={!!info?.has_update}>
          {info?.latest_version || "--"}
        </Typography.Text>
        {info?.prerelease ? (
          <Tag color="orange" style={{ marginLeft: 8 }}>
            预发布
          </Tag>
        ) : null}
      </div>

      {buildTimeText(info) ? (
        <Typography.Text type="secondary">
          {buildTimeText(info)}
        </Typography.Text>
      ) : null}

      {loading ? (
        <Typography.Text type="secondary">正在检查更新…</Typography.Text>
      ) : (
        <Typography.Text type={info?.has_update ? "success" : "secondary"}>
          {info?.message}
        </Typography.Text>
      )}

      {info?.release_notes && info.has_update && !downloading ? (
        <div>
          <Typography.Text type="secondary">更新内容</Typography.Text>
          <Typography.Paragraph
            style={{
              whiteSpace: "pre-wrap",
              maxHeight: 160,
              overflow: "auto",
            }}
          >
            {info.release_notes}
          </Typography.Paragraph>
        </div>
      ) : null}

      {downloading && progress ? (
        <div>
          <Progress percent={percent} status="active" />
          <Typography.Text type="secondary">{progress.message}</Typography.Text>
        </div>
      ) : null}

      {progress?.status === "downloaded" ? (
        <Alert
          type="success"
          showIcon
          message="升级包已下载完成"
          description={`重启面板后自动完成替换${
            info?.target_path ? `（程序路径：${info.target_path}）` : ""
          }`}
        />
      ) : null}
    </>
  );
}
