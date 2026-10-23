/**
 * SSH 守护 — 自定义服务与路径表单
 *
 * 留空表示按环境自动探测；自定义值可在开启 / 应用前单独校验
 * （服务须为系统中真实存在的 systemd 单元，目录须为守护库支持的形态）。
 */
import { Alert, Button, Input, Space, Typography } from "antd";
import { CheckCircleOutlined } from "@ant-design/icons";
import type { SSHGuardianStatus } from "@/types/ssh/guardian";

interface Props {
  status: SSHGuardianStatus;
  service: string;
  sourceDir: string;
  checking: boolean;
  checkErrors: string[];
  /** 表单是否已初始化（未初始化时不显示提示文案） */
  filled: boolean;
  onServiceChange: (value: string) => void;
  onSourceDirChange: (value: string) => void;
  onCheck: () => void;
}

export default function GuardianCustomForm({
  status,
  service,
  sourceDir,
  checking,
  checkErrors,
  filled,
  onServiceChange,
  onSourceDirChange,
  onCheck,
}: Props) {
  return (
    <>
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 12 }}
        message="留空表示按环境自动探测"
        description="自定义服务名须是本机真实存在的 systemd 服务（如 sshd、ssh 或自定义单元名）；配置源目录须是编译安装前缀（含 bin/ssh、sbin/sshd、etc/sshd_config）或 /etc/ssh。填写后建议先点「校验配置」。"
      />
      <Space direction="vertical" size={8} style={{ width: "100%" }}>
        <Input
          addonBefore="SSH 服务名"
          placeholder={`自动探测（当前 ${status.service || "-"}）`}
          value={service}
          onChange={(e) => onServiceChange(e.target.value)}
          allowClear
        />
        <Input
          addonBefore="配置源目录"
          placeholder={`自动探测（当前 ${status.source || "-"}）`}
          value={sourceDir}
          onChange={(e) => onSourceDirChange(e.target.value)}
          allowClear
        />
      </Space>
      <Space style={{ marginTop: 10 }} wrap>
        <Button
          size="small"
          icon={<CheckCircleOutlined />}
          loading={checking}
          onClick={onCheck}
        >
          校验配置
        </Button>
        {checkErrors.length === 0 && filled && (
          <Typography.Text type="secondary">
            留空即按环境自动探测，不填可跳过校验
          </Typography.Text>
        )}
      </Space>
      {checkErrors.length > 0 && (
        <Alert
          type="error"
          showIcon
          style={{ marginTop: 10 }}
          message="校验未通过"
          description={
            <ul style={{ margin: 0, paddingLeft: 18 }}>
              {checkErrors.map((item) => (
                <li key={item}>{item}</li>
              ))}
            </ul>
          }
        />
      )}
    </>
  );
}
