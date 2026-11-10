/** AI 平台账户页头部：简介、主要操作与状态汇总卡片 */
import { Button } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import type { AiAccount } from "@/types/aiAsset";
import { lastCheckedAt, summarizeAccounts, timeText } from "./AccountColumns";

interface Props {
  rows: AiAccount[];
  refreshing: boolean;
  onCreate: () => void;
  onRefreshAll: () => void;
}

export default function AccountSummary({
  rows,
  refreshing,
  onCreate,
  onRefreshAll,
}: Props) {
  const { ok, failed, quota } = summarizeAccounts(rows);
  return (
    <>
      <div className="ai-asset-hero">
        <h2>密钥集中托管，状态与余额一目了然</h2>
        <p>
          账户归属于平台，密钥加密保存且只显示脱敏预览。进入页面自动检测一次，后端每
          5 分钟定时巡检； 通过验证的账户可一键切换给运维助手，并在安装 AI
          应用时快速绑定。
        </p>
        <div className="ai-asset-hero-actions">
          <Button type="primary" icon={<PlusOutlined />} onClick={onCreate}>
            新增账户
          </Button>
          <Button
            icon={<ReloadOutlined />}
            loading={refreshing}
            onClick={onRefreshAll}
          >
            全部刷新
          </Button>
        </div>
      </div>
      <div className="ai-asset-stats">
        <div className="ai-asset-stat">
          <div className="ai-asset-stat-label">账户总数</div>
          <div className="ai-asset-stat-value">{rows.length}</div>
        </div>
        <div className="ai-asset-stat">
          <div className="ai-asset-stat-label">连接正常</div>
          <div className="ai-asset-stat-value" style={{ color: "#16a34a" }}>
            {ok}
          </div>
        </div>
        <div className="ai-asset-stat">
          <div className="ai-asset-stat-label">连接异常</div>
          <div
            className="ai-asset-stat-value"
            style={{ color: failed ? "#dc2626" : undefined }}
          >
            {failed}
          </div>
        </div>
        <div className="ai-asset-stat">
          <div className="ai-asset-stat-label">可用余额合计</div>
          <div className="ai-asset-stat-value">{quota.toFixed(2)}</div>
        </div>
        <div className="ai-asset-stat">
          <div className="ai-asset-stat-label">最近巡检</div>
          <div className="ai-asset-stat-value" style={{ fontSize: 14 }}>
            {timeText(lastCheckedAt(rows))}
          </div>
        </div>
      </div>
    </>
  );
}
