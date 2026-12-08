/**
 * 安装向导第二步（原生包应用）：展示包格式、包名、下载地址、包管理器命令
 * 与依赖风险提示。安装包由系统包管理器安装，服务由包自带 systemd 单元管理，
 * 面板不写 unit、不向包自带服务注入 .env。
 */
import { Alert, Space, Typography } from "antd";
import {
  CloudDownloadOutlined,
  ExclamationCircleOutlined,
  FolderOpenOutlined,
} from "@ant-design/icons";
import type { StorePlanPackage } from "@/types/store/response";

interface Props {
  plan: StorePlanPackage;
  warnings: string[];
  portConflicts: string[];
}

export default function InstallPackageStep({
  plan,
  warnings,
  portConflicts,
}: Props) {
  const installCommand =
    plan.format === "rpm"
      ? `rpm -Uvh ${plan.package_file}`
      : `dpkg -i ${plan.package_file}`;
  return (
    <>
      <Alert
        type="info"
        showIcon
        icon={<CloudDownloadOutlined />}
        style={{ marginBottom: 12 }}
        title={`原生安装包：下载 .${plan.format} 并交给系统包管理器安装`}
        description={`安装时从 ${plan.url} 下载安装包到 ${plan.work_dir}，执行 ${installCommand}。服务 ${plan.service}.service 由安装包自带，启停走 systemctl，日志走 journalctl。`}
      />
      <Alert
        type="warning"
        showIcon
        icon={<ExclamationCircleOutlined />}
        style={{ marginBottom: 12 }}
        title="仅支持无外部依赖的自包含安装包"
        description="面板只安装单个安装包，不解析、不自动补装依赖。除系统基础库外还需要额外依赖的环境会安装失败，请先确认目标主机满足依赖或改用其它部署形态。"
      />
      {portConflicts.length > 0 ? (
        <Alert
          type="error"
          showIcon
          title="端口占用冲突，安装已暂停"
          description={`${portConflicts.join("；")}。请返回第一步修改宿主机端口，或停止占用该端口的服务后重新预览。`}
          style={{ marginBottom: 8 }}
        />
      ) : null}
      {warnings.map((item) => (
        <Alert
          key={item}
          type="warning"
          showIcon
          title={item}
          style={{ marginBottom: 8 }}
        />
      ))}
      <Space orientation="vertical" size={4}>
        <Typography.Text>
          <FolderOpenOutlined /> 安装包下载地址：
          <Typography.Text code copyable>
            {plan.url}
          </Typography.Text>
        </Typography.Text>
        <Typography.Text>
          系统包名：
          <Typography.Text code copyable>
            {plan.name}
          </Typography.Text>
        </Typography.Text>
        <Typography.Text>
          包管理器：
          <Typography.Text code>
            {plan.manager}（{plan.format}）
          </Typography.Text>
        </Typography.Text>
        <Typography.Text type="secondary">
          本次安装版本：{plan.version || "应用注册版本"}
        </Typography.Text>
      </Space>
    </>
  );
}
