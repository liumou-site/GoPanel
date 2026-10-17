/** 应用卡片底部的来源信息：项目地址 + 作者 + 发布者（均可点击跳转） */
import { Fragment } from "react";
import type { ReactNode } from "react";
import { Typography } from "antd";
import { LinkOutlined, ShopOutlined, UserOutlined } from "@ant-design/icons";
import type { StoreAppItem } from "@/types/store/response";
import { normalizeExternalURL } from "./storeLinks";

/** 元信息行的分隔符（各条目之间） */
function MetaSeparator() {
  return <span className="store-app-meta-sep">·</span>;
}

/** 单个主体条目：有主页时渲染为链接，否则仅显示名称（不可点击避免死链） */
function MetaSubject(props: {
  icon: ReactNode;
  name: string;
  url: string;
  linkTitle: string;
}) {
  const { icon, name, url, linkTitle } = props;
  if (url) {
    return (
      <a
        href={url}
        target="_blank"
        rel="noreferrer noopener"
        title={`${linkTitle}：${url}`}
        onClick={(e) => e.stopPropagation()}
      >
        {icon} {name}
      </a>
    );
  }
  return (
    <span title={name}>
      {icon} {name}
    </span>
  );
}

/** 项目地址 / 作者 / 发布者都缺省时不渲染（避免卡片出现空行） */
export default function AppMetaLine({ app }: { app: StoreAppItem }) {
  const projectURL = normalizeExternalURL(app.project_url);
  const author = (app.author || "").trim();
  const authorURL = normalizeExternalURL(app.author_url);
  const publisher = (app.publisher || "").trim();
  const publisherURL = normalizeExternalURL(app.publisher_url);
  if (!projectURL && !author && !publisher) {
    return null;
  }
  const parts: ReactNode[] = [];
  if (projectURL) {
    parts.push(
      <a
        key="project"
        href={projectURL}
        target="_blank"
        rel="noreferrer noopener"
        title={`打开项目地址：${projectURL}`}
        onClick={(e) => e.stopPropagation()}
      >
        <LinkOutlined /> 项目地址
      </a>,
    );
  }
  if (author) {
    parts.push(
      <MetaSubject
        key="author"
        icon={<UserOutlined />}
        name={author}
        url={authorURL}
        linkTitle="打开作者主页"
      />,
    );
  }
  if (publisher) {
    parts.push(
      <MetaSubject
        key="publisher"
        icon={<ShopOutlined />}
        name={publisher}
        url={publisherURL}
        linkTitle="打开发布者主页"
      />,
    );
  }
  return (
    <Typography.Paragraph
      className="store-app-meta"
      type="secondary"
      ellipsis={{ rows: 1, tooltip: projectURL || undefined }}
    >
      {parts.map((node, index) => (
        <Fragment key={index}>
          {index > 0 ? <MetaSeparator /> : null}
          {node}
        </Fragment>
      ))}
    </Typography.Paragraph>
  );
}
