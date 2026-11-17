/** 在线检查更新面板（升级区域左半）：更新通道切换、当前/最新版本与更新说明入口 */

import { Button, Radio, Space, Tag, Tooltip } from "antd";
import type { UpgradeInfo } from "@/types/upgrade/response";
import { buildTimeText } from "@/utils/upgrade";

/** 更新方式的中文说明 */
const METHOD_LABEL: Record<string, string> = {
  binary: "下载升级包并重启面板",
  manual: "到发布页面手动下载",
};

/** 更新通道候选（与商店渠道配色一致：stable 绿 / dev 紫） */
const CHANNEL_OPTIONS = [
  {
    value: "stable",
    label: "稳定版",
    color: "green",
    desc: "只检测正式发布版本，适合生产环境",
  },
  {
    value: "dev",
    label: "开发版",
    color: "purple",
    desc: "包含预发布版本，可提前体验新功能",
  },
];

interface UpgradeCheckPanelProps {
  info: UpgradeInfo | null; /** 版本升级信息（必填，null 表示未加载） */
  checking: boolean; /** 正在检查更新状态（必填） */
  channel: string; /** 当前更新通道（空表示尚未加载，必填） */
  changing: boolean; /** 正在切换通道状态（必填） */
  onCheck: () => void; /** 点击检查更新按钮回调（必填） */
  onChangeChannel: (channel: string) => void; /** 切换更新通道回调（必填） */
  onShowDetail: () => void; /** 查看更新详情回调（必填） */
}

export default function UpgradeCheckPanel({
  info,
  checking,
  channel,
  changing,
  onCheck,
  onChangeChannel,
  onShowDetail,
}: UpgradeCheckPanelProps) {
  return (
    <section className="upgrade-pane">
      <div className="upgrade-pane-head">
        <span className="upgrade-pane-title">在线检查更新</span>
        <Button size="small" loading={checking} onClick={onCheck}>
          检查更新
        </Button>
      </div>
      <Space orientation="vertical" size={8} style={{ width: "100%" }}>
        <Space size={8} wrap>
          <span>更新通道：</span>
          <Radio.Group
            size="small"
            value={channel || undefined}
            onChange={(e) => onChangeChannel(e.target.value)}
            disabled={changing || !channel}
          >
            {CHANNEL_OPTIONS.map((item) => (
              <Tooltip key={item.value} title={item.desc}>
                <Radio.Button value={item.value}>{item.label}</Radio.Button>
              </Tooltip>
            ))}
          </Radio.Group>
        </Space>
        <div>
          当前版本：{info?.current_version || "--"}
          {info?.method ? (
            <Tag color="blue" style={{ marginLeft: 8 }}>
              {METHOD_LABEL[info.method] ?? info.method}
            </Tag>
          ) : null}
        </div>
        <div>
          最新版本：{info?.latest_version || "--"}
          {info?.prerelease ? (
            <Tag color="orange" style={{ marginLeft: 8 }}>
              预发布
            </Tag>
          ) : null}
        </div>
        {buildTimeText(info) ? <div>{buildTimeText(info)}</div> : null}
        <div
          style={{
            color: info?.has_update ? "var(--success)" : "var(--text-2)",
          }}
        >
          {info?.message || "尚未获取版本信息"}
        </div>
        <Space>
          <Button
            type="primary"
            disabled={!info?.has_update}
            onClick={onShowDetail}
          >
            查看更新详情
          </Button>
        </Space>
      </Space>
    </section>
  );
}
