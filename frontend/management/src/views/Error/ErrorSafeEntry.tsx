/**
 * 安全入口引导页
 *
 * 场景：后端启用安全入口后，未登录访问端口（`/`、`/login`）不再直接进入登录页，
 * 而是进入本页；页面说明「管理入口已受保护」，并给出查看 / 重置安全入口的步骤。
 *
 * 安全约定：本页**不显示**安全入口地址，也不做任何可推导随机路径的提示；
 * 文案与命令由后端按部署方式（二进制 / systemd / Docker）下发，
 * 前端只负责展示，避免前后端出现不一致的「权威说明」。
 */
import { useEffect, useState } from "react";
import { Alert, Card, List, Skeleton, Tag, Typography } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import { getSafeEntryGuide } from "@/api/auth";
import type { SafeEntryGuide } from "@/types/auth/response";
import { reportError } from "@/utils/error";

// 后端不可用（前端容器无法连到后端）时的兜底文案：
// 只描述「怎么查/怎么重置」，同样不包含任何随机路径信息
const FALLBACK: SafeEntryGuide = {
  title: "管理入口已受保护",
  description:
    "该端口已启用安全入口：登录页不再从根路径进入，因此直接访问端口会看到本提示。",
  deploy: {
    kind: "binary",
    label: "未知（后端未连接）",
    binaryName: "GoPanel",
    binaryPath: "./GoPanel",
    workDir: ".",
    configFile: "config/config.yaml",
    inContainer: false,
  },
  steps: [
    {
      title: "查看当前安全入口地址",
      description: "在服务器终端执行以下命令，会输出随机路径与完整登录地址：",
      commands: ["./GoPanel -se"],
    },
    {
      title: "重置安全入口地址",
      description: "路径已遗忘时执行以下命令，会生成新的随机路径：",
      commands: ["./GoPanel -sr"],
    },
  ],
  extraTips: [
    "出于安全考虑，本页面不会显示安全入口地址。",
    "Docker 部署请先 docker exec -it <容器名> sh 进入容器再执行上述命令。",
  ],
};

export default function SafeEntryGuidePage() {
  const [guide, setGuide] = useState<SafeEntryGuide | null>(null);
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let active = true;
    getSafeEntryGuide()
      .then((data) => {
        if (active) setGuide(data);
      })
      .catch((err) => {
        // 后端不可达 / 返回异常时使用兜底文案，保证页面仍可读
        reportError(err, "获取安全入口引导信息");
        if (active) setFailed(true);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  const data = guide || FALLBACK;
  const deployTagColor =
    data.deploy.kind === "docker"
      ? "blue"
      : data.deploy.kind === "systemd"
        ? "geekblue"
        : "default";

  return (
    <div className="safe-entry-guide">
      <Card style={{ maxWidth: 780, width: "100%" }}>
        <div style={{ marginBottom: 16 }}>
          <Tag color="processing" icon={<SafetyCertificateOutlined />}>
            GoPanel · 安全入口
          </Tag>
          <Typography.Title level={4} style={{ margin: "12px 0 4px" }}>
            {data.title}
          </Typography.Title>
          <Typography.Paragraph type="secondary" style={{ marginBottom: 8 }}>
            {data.description}
          </Typography.Paragraph>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            当前部署方式：
            <Tag color={deployTagColor} style={{ marginLeft: 4 }}>
              {data.deploy.label}
            </Tag>
            程序路径：
            <Typography.Text code>{data.deploy.binaryPath}</Typography.Text>
            <br />
            工作目录：
            <Typography.Text code>{data.deploy.workDir}</Typography.Text>
            {data.deploy.configFile ? (
              <>
                {" "}
                配置文件：
                <Typography.Text code>{data.deploy.configFile}</Typography.Text>
              </>
            ) : null}
          </Typography.Text>
        </div>

        {failed && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
            message="未能读取后端引导信息，以下为通用步骤"
            description="后端暂时不可达（例如前端容器无法连接后端），请确认 BACKEND_URL / 端口映射是否正确。"
          />
        )}

        <Skeleton loading={loading} active paragraph={{ rows: 6 }}>
          <Typography.Title level={5} style={{ marginTop: 0 }}>
            如何查看或重置安全入口
          </Typography.Title>
          <List
            itemLayout="vertical"
            dataSource={data.steps}
            renderItem={(step, index) => (
              <List.Item key={step.title}>
                <Typography.Text strong>
                  {index + 1}. {step.title}
                </Typography.Text>
                <div>
                  <Typography.Text type="secondary">
                    {step.description}
                  </Typography.Text>
                </div>
                <pre className="command-block">{step.commands.join("\n")}</pre>
                {step.note && (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {step.note}
                  </Typography.Text>
                )}
              </List.Item>
            )}
          />
          <Typography.Title level={5}>补充说明</Typography.Title>
          <ul className="tips">
            {data.extraTips.map((tip) => (
              <li key={tip}>
                <Typography.Text type="secondary">{tip}</Typography.Text>
              </li>
            ))}
          </ul>
        </Skeleton>

        <Typography.Paragraph
          type="secondary"
          style={{ marginTop: 16, marginBottom: 0, fontSize: 12 }}
        >
          请勿把安全入口地址写入公开文档或提交到代码仓库。
          {data.requestId ? <> request_id: {data.requestId}</> : null}
        </Typography.Paragraph>
      </Card>
    </div>
  );
}
