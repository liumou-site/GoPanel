/** 关于系统：展示项目信息（版本类型 / 版本号 / 构建环境 / 发行信息） */
import { useEffect, useState } from "react";
import {
  Alert,
  Card,
  Descriptions,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { GithubOutlined, InfoCircleOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import { getAboutInfo } from "@/api/upgrade";
import type { AboutInfo } from "@/types/upgrade/response";
import { reportError } from "@/utils/error";

/** 版本类型中文标签（后端 channel_label 缺省时兜底） */
const channelLabel = (info: AboutInfo): string => {
  if (info.channel_label) return info.channel_label;
  return info.channel === "dev" ? "开发版" : "正式版";
};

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
    ({ binary: "二进制替换", manual: "手动升级" })[m || ""] || "--";

  /** 版本号展示：正式版补 v 前缀（发布标签不带 v 时），开发版恒定 dev */
  const versionText = (info: AboutInfo): string => {
    if (!info.version) return "--";
    if (info.version === "dev" || info.version.startsWith("v")) {
      return info.version;
    }
    return `v${info.version}`;
  };

  const items = info
    ? [
        {
          key: "channel",
          label: "版本类型",
          children: (
            <Tag color={info.channel === "dev" ? "orange" : "green"}>
              {channelLabel(info)}
            </Tag>
          ),
        },
        {
          key: "version",
          label: "版本号",
          children: versionText(info),
        },
        {
          key: "commit",
          label: "构建提交",
          children: info.commit ? (
            <Typography.Text copyable={{ text: info.commit }}>
              {info.commit.slice(0, 8)}
            </Typography.Text>
          ) : (
            "--"
          ),
        },
        {
          key: "build_date",
          label: "构建时间",
          children: info.build_date || "--",
        },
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
          key: "target",
          label: "安装路径",
          children: info.target_path || "--",
        },
      ]
    : [];

  return (
    <div>
      <PageTitle title="关于系统" subTitle="查看面板项目信息" />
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
                message={`当前版本：${channelLabel(info)} ${versionText(info)}`}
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
