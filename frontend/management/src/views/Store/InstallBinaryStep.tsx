/**
 * 安装向导第二步（二进制应用）：展示下载 / 解压 / 可执行文件 / 软链接 /
 * systemd 单元计划。二进制应用没有 compose 编排文件，安装由面板执行：
 * 下载 .tar.gz → 解压到工作目录 → 配置可执行文件 → 注册 systemd 单元 →
 * （勾选自动启动时）enable + start。本步只读，不支持编辑单元内容。
 */
import { Alert, Collapse, Input, Space, Typography } from "antd";
import {
  CloudDownloadOutlined,
  FileExclamationOutlined,
  FolderOpenOutlined,
  LinkOutlined,
} from "@ant-design/icons";
import type { StorePlanBinary } from "@/types/store/response";

interface Props {
  /** 二进制应用的安装计划（url / binary_path / symlink / unit） */
  binary: StorePlanBinary;
  /** 安装警告信息列表 */
  warnings: string[];
  /** 宿主机端口冲突（非空时「开始安装」已禁用，需返回修改端口） */
  portConflicts: string[];
  /** 统一规范下将落盘的明文变量文件路径（.env） */
  envFile: string;
  /** 统一规范下 .env 的最终明文内容（含已有条目与注释） */
  envContent: string;
}

export default function InstallBinaryStep({
  binary,
  warnings,
  portConflicts,
  envFile,
  envContent,
}: Props) {
  return (
    <>
      <Alert
        type="info"
        showIcon
        icon={<CloudDownloadOutlined />}
        style={{ marginBottom: 12 }}
        title="二进制应用：下载 .tar.gz 归档并注册为 systemd 服务"
        description={`安装时从 ${binary.url} 下载归档（仅支持 .tar.gz），解压到工作目录 ${binary.work_dir}，定位可执行文件 ${binary.binary_path} 并设置可执行权限，然后把下方单元配置写入 ${binary.unit_file} 并 daemon-reload。服务由 systemd 管理：启停走 systemctl，日志走 journalctl，卸载先停服再清理文件。`}
      />
      {binary.symlink ? (
        <Alert
          type="success"
          showIcon
          icon={<LinkOutlined />}
          style={{ marginBottom: 12 }}
          title="安装后将软链接到 /usr/local/bin"
          description={`把 ${binary.binary_path} 链接到 /usr/local/bin，可在命令行直接调用（PATH 变量路径）；卸载时若链接指向应用目录内文件则一并删除。`}
        />
      ) : null}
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
      <Space orientation="vertical" size={4} style={{ marginBottom: 12 }}>
        <Typography.Text>
          <FolderOpenOutlined /> 解压工作目录：
          <Typography.Text code copyable>
            {binary.work_dir}
          </Typography.Text>
        </Typography.Text>
        <Typography.Text>
          <FileExclamationOutlined /> 可执行文件（解压后相对路径）：
          <Typography.Text code copyable>
            {binary.binary_path}
          </Typography.Text>
        </Typography.Text>
        <Typography.Text type="secondary">
          systemd 单元落盘路径：
          <Typography.Text code copyable>
            {binary.unit_file}
          </Typography.Text>
        </Typography.Text>
      </Space>
      {envContent ? (
        <Collapse
          size="small"
          style={{ marginBottom: 12 }}
          items={[
            {
              key: "env",
              label: `${envFile || ".env"}（明文变量预览，unit 可用 EnvironmentFile 引用）`,
              children: (
                <Input.TextArea
                  value={envContent}
                  readOnly
                  rows={Math.min(14, envContent.split("\n").length + 1)}
                  style={{ fontFamily: "monospace" }}
                />
              ),
            },
          ]}
        />
      ) : null}
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title="应用自带的 systemd 单元配置（落盘时替换 ${WORKDIR} / ${BINARY} 占位符）"
        description="单元配置由应用作者提供，安装时写入 /etc/systemd/system/gopanel-<标识>.service 并 daemon-reload；ExecStart 可引用 ${WORKDIR}（解压目录）与 ${BINARY}（可执行文件绝对路径）。本步只读，如需调整请在应用描述中修改 [binary] unit 后重新同步仓库。"
      />
      <Input.TextArea
        value={binary.unit}
        readOnly
        rows={16}
        spellCheck={false}
        style={{
          fontFamily: "monospace",
          background: "var(--glass-bg-strong)",
        }}
      />
    </>
  );
}
