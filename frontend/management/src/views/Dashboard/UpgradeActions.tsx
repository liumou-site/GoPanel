/**
 * 升级弹窗的底部操作区
 *
 * 按钮随步骤变化：预览步骤给「确认并下载 / 忽略 / 重新检查」，下载完成给
 * 「重启面板并生效」。可用性判断也收在这里，避免弹窗里堆一长串 disabled 条件：
 *   - 没有可用的发布附件（manual 形态）不允许进度下载；
 *   - 版本被忽略时先取消忽略；
 *   - 预览已判定分区空间不足时直接拦住（避免必然失败的下载）。
 */
import { Button, Space } from "antd";
import type { UpgradeInfo, UpgradePreview } from "@/types/upgrade/response";

interface Props {
  step: number; /** 当前步骤：0 预览 / 1 下载 / 2 重启（必填） */
  info: UpgradeInfo | null; /** 版本信息（必填） */
  preview: UpgradePreview | null; /** 预览数据（必填，null 表示还没取到） */
  loading: boolean; /** 预览加载中（必填） */
  downloading: boolean; /** 下载中（必填） */
  restarting: boolean; /** 重启中（必填） */
  onDownload: () => void; /** 确认并下载回调（必填） */
  onRestart: () => void; /** 重启面板回调（必填） */
  onIgnore: () => void; /** 忽略该版本回调（必填） */
  onUnignore: () => void; /** 取消忽略回调（必填） */
  onRecheck: () => void; /** 重新检查回调（必填） */
}

export default function UpgradeActions({
  step,
  info,
  preview,
  loading,
  downloading,
  restarting,
  onDownload,
  onRestart,
  onIgnore,
  onUnignore,
  onRecheck,
}: Props) {
  const hasUpdate = !!info?.has_update;
  const blocked =
    !preview?.can_upgrade || !!info?.ignored || preview?.disk.enough === false;

  return (
    <Space wrap style={{ marginTop: 16 }}>
      {step === 0 && hasUpdate ? (
        <Button
          type="primary"
          loading={downloading || loading}
          disabled={blocked}
          onClick={onDownload}
        >
          确认并下载{info?.latest_tag ? ` ${info.latest_tag}` : ""}
        </Button>
      ) : null}
      {step === 2 ? (
        <Button type="primary" danger loading={restarting} onClick={onRestart}>
          重启面板并生效
        </Button>
      ) : null}
      {info?.release_url ? (
        <Button
          href={info.release_url}
          target="_blank"
          rel="noopener noreferrer"
        >
          查看发布页面
        </Button>
      ) : null}
      {step === 0 && hasUpdate && info?.ignored ? (
        <Button onClick={onUnignore}>取消忽略该版本</Button>
      ) : null}
      {step === 0 && hasUpdate && !info?.ignored ? (
        <Button onClick={onIgnore}>忽略此版本</Button>
      ) : null}
      <Button onClick={onRecheck} loading={loading}>
        重新检查
      </Button>
    </Space>
  );
}
