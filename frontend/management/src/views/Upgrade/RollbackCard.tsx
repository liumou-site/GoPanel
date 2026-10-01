/**
 * 版本回滚卡片
 *
 * 展示是否存在可回滚的历史版本备份（升级时自动保留的 GoPanel.bak），
 * 支持一键回滚：当前程序与备份互换并重启面板，可反复执行切回新版本。
 * 容器部署或无备份时整卡提示不可用。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Card,
  Popconfirm,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { RollbackOutlined } from "@ant-design/icons";
import { getRollbackStatus, rollbackUpgrade } from "@/api/upgrade";
import type { RollbackStatus } from "@/types/upgrade/response";
import { formatBytes, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";
import { waitForPanelAndRedirect } from "@/utils/restart";

export default function RollbackCard() {
  const [status, setStatus] = useState<RollbackStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [rolling, setRolling] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setStatus(await getRollbackStatus());
    } catch (err) {
      message.error(reportError(err, "读取回滚状态失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const doRollback = async () => {
    setRolling(true);
    try {
      const res = await rollbackUpgrade();
      message.success(res.message || "回滚完成，面板即将重启");
      // 重启恢复后自动跳转到安全入口登录地址（未启用则回当前页）
      waitForPanelAndRedirect(res.login_url ?? "");
    } catch (err) {
      message.error(reportError(err, "回滚失败"));
      setRolling(false);
      load();
    }
  };

  if (!status || !status.available) {
    return null;
  }

  return (
    <Card title="版本回滚" loading={loading}>
      {status.has_backup ? (
        <Space direction="vertical" size={8} style={{ width: "100%" }}>
          <Space size={8} wrap>
            <span>检测到升级备份：</span>
            <Tag color="blue">可回滚</Tag>
            <Typography.Text type="secondary" className="pm-mono">
              {formatBytes(status.backup_size)} ·{" "}
              {formatDateTime(status.backup_mod_time)}
            </Typography.Text>
          </Space>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            回滚会把当前程序与备份互换并自动重启面板；如需切回新版本，再次点击即可。
          </Typography.Text>
          <Space>
            <Popconfirm
              title="回滚到上一版本？"
              description="面板将自动重启并运行备份版本，期间服务短暂不可用"
              okText="回滚"
              onConfirm={doRollback}
            >
              <Button danger icon={<RollbackOutlined />} loading={rolling}>
                回滚到上一版本
              </Button>
            </Popconfirm>
          </Space>
        </Space>
      ) : (
        <Typography.Text type="secondary">
          暂无可回滚的备份：完成一次在线升级（或手动上传升级包并重启）后，系统会自动保留上一版本。
        </Typography.Text>
      )}
    </Card>
  );
}
