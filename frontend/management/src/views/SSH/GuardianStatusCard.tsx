/**
 * SSH 守护 — 状态卡片（运行状态 / 配置信息 / 守护统计）
 */
import { Button, Descriptions, Tag, Typography } from "antd";
import type { SSHGuardianStatus } from "@/types/ssh/guardian";

interface Props {
  status: SSHGuardianStatus;
  /** 打开最近日志 */
  onShowLogs: () => void;
}

export default function GuardianStatusCard({ status, onShowLogs }: Props) {
  return (
    <>
      <Descriptions size="small" column={2} bordered>
        <Descriptions.Item label="配置初始化">
          {status.initialized ? (
            <Tag color="green">已初始化</Tag>
          ) : (
            <Tag>未初始化</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="监控状态">
          {status.running ? (
            <Tag color="green">运行中</Tag>
          ) : (
            <Tag color={status.initialized ? "orange" : "default"}>已停止</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="开机自动恢复">
          {status.enabled ? <Tag color="green">已开启</Tag> : <Tag>未开启</Tag>}
        </Descriptions.Item>
        <Descriptions.Item label="检测间隔">
          {status.interval} 秒
        </Descriptions.Item>
        <Descriptions.Item label="运行时长">
          {status.uptime || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="SSH 服务">
          <Typography.Text className="ssh-mono" copyable>
            {status.service || "-"}
          </Typography.Text>
          {status.custom_service ? (
            <Tag style={{ marginLeft: 6 }}>手动</Tag>
          ) : (
            <Tag style={{ marginLeft: 6 }}>自动</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="安装形态">
          {status.default_install ? (
            <Tag color="blue">系统包安装</Tag>
          ) : (
            <Tag>编译安装</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="监听端口">
          {status.port || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="配置文件">
          <Typography.Text className="ssh-mono" copyable>
            {status.config_file || "-"}
          </Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label="SSH 配置源">
          <Typography.Text className="ssh-mono" copyable>
            {status.source || "-"}
          </Typography.Text>
          {status.custom_source_dir ? (
            <Tag style={{ marginLeft: 6 }}>手动</Tag>
          ) : (
            <Tag style={{ marginLeft: 6 }}>自动</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="备份目录">
          <Typography.Text className="ssh-mono" copyable>
            {status.backup_dir || "-"}
          </Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label="日志">
          <Button
            type="link"
            size="small"
            style={{ paddingInline: 0 }}
            onClick={onShowLogs}
          >
            查看最近日志
          </Button>
        </Descriptions.Item>
      </Descriptions>
      <Descriptions
        size="small"
        column={2}
        bordered
        title="守护统计"
        style={{ marginTop: 16 }}
      >
        <Descriptions.Item label="监控周期">
          {status.check_count} 次
        </Descriptions.Item>
        <Descriptions.Item label="成功恢复">
          {status.recover_count > 0 ? (
            <Tag color="green">{status.recover_count} 次</Tag>
          ) : (
            `${status.recover_count} 次`
          )}
        </Descriptions.Item>
        <Descriptions.Item label="最近检查">
          {status.last_check || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="最近恢复">
          {status.last_recover || "-"}
        </Descriptions.Item>
      </Descriptions>
    </>
  );
}
