/** 关于系统：展示项目信息（版本 / 构建环境 / 发行信息） */
import { useEffect, useState } from "react";
import { Alert, Card, Descriptions, Space, Typography, message } from "antd";
import { GithubOutlined, InfoCircleOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import { getAboutInfo } from "@/api/upgrade";
import type { AboutInfo } from "@/types/upgrade/response";
import { reportError } from "@/utils/error";

export default function ManagerAbout() {
  const [info, setInfo] = useState<AboutInfo | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    getAboutInfo()
      .then((data) => {
        if (alive) setInfo(data);
      })
      .catch((err) => message.error(reportError(err, "加载项目信息失败")))
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  const methodLabel = (m?: string) =>
    ({ binary: "二进制替换", docker: "容器镜像", manual: "手动升级" })[
      m || ""
    ] || "--";

  const items = info
    ? [
        { key: "version", label: "版本", children: info.version || "--" },
        { key: "package", label: "发行包", children: info.package || "--" },
        { key: "go", label: "Go 版本", children: info.go_version || "--" },
        {
          key: "os",
          label: "构建平台",
          children: `${info.os || "--"} / ${info.arch || "--"}`,
        },
        { key: "author", label: "作者", children: info.author || "--" },
        {
          key: "method",
          label: "更新方式",
          children: methodLabel(info.upgrade_method),
        },
        {
          key: "container",
          label: "运行环境",
          children: info.in_container ? "容器内" : "宿主机",
        },
        {
          key: "target",
          label: "安装路径",
          children: info.target_path || "--",
        },
      ]
    : [];

  return (
    <div>
      <PageTitle title="关于系统" subTitle="查看面板项目信息与运行环境" />
      <Space direction="vertical" size={16} style={{ width: "100%" }}>
        <Card loading={loading}>
          {info ? (
            <Space direction="vertical" size={16} style={{ width: "100%" }}>
              <Typography.Title level={3} style={{ margin: 0 }}>
                {info.name || "GoPanel"}
              </Typography.Title>
              <Alert
                type="info"
                showIcon
                icon={<InfoCircleOutlined />}
                message={`当前版本 v${info.version || "--"}`}
                description={
                  info.restartable
                    ? "面板支持在线升级，可在「软件升级」中检查并应用新版本。"
                    : "当前环境不支持在线替换升级，可在「软件升级」中手动上传升级包。"
                }
              />
              <Descriptions
                size="small"
                column={2}
                bordered
                items={items}
                labelStyle={{ width: 110 }}
              />
              <Space wrap>
                {info.repo_url && (
                  <Typography.Link
                    href={info.repo_url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    <GithubOutlined /> 项目仓库
                  </Typography.Link>
                )}
                {info.release_url && (
                  <Typography.Link
                    href={info.release_url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    发布页面
                  </Typography.Link>
                )}
              </Space>
            </Space>
          ) : (
            !loading && (
              <Typography.Text type="secondary">暂无项目信息</Typography.Text>
            )
          )}
        </Card>
      </Space>
    </div>
  );
}
