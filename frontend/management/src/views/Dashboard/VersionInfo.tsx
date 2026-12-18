/** 版本信息卡片（对应原模板 index.html 欢迎区的 Version/BUILD/COMMIT） */
import { Descriptions, Typography } from "antd";
import type { BuildInfo } from "@/types/dashboard/response";

interface Props {
  info?: BuildInfo; /** 版本构建信息（可选，为空则不渲染） */
}

export default function VersionInfo({ info }: Props) {
  if (!info) return null;
  const items = [
    { key: "version", label: "版本", children: info.Number || "--" },
    { key: "label", label: "标签", children: info.Label || "--" },
    { key: "buildTime", label: "构建时间", children: info.BuildTime || "--" },
    { key: "commit", label: "COMMIT", children: info.CommitID || "--" },
    { key: "arch", label: "Arch", children: info.BuildArch || "--" },
    {
      key: "docs",
      label: "文档",
      children: (
        <Typography.Link
          href="https://docs.gopanel.liumou.site/#/docs/index"
          target="_blank"
          rel="noreferrer"
        >
          docs.gopanel.liumou.site
        </Typography.Link>
      ),
    },
  ];
  return <Descriptions size="small" column={2} items={items} />;
}
