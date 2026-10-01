/** 应用卡片底部的来源信息：项目地址 + 作者 / 团队名称（均可点击跳转） */
import { Typography } from "antd";
import { LinkOutlined, UserOutlined } from "@ant-design/icons";
import type { StoreAppItem } from "@/types/store/response";
import { normalizeExternalURL } from "./storeLinks";

/** 元信息行的分隔符（项目地址与作者之间） */
function MetaSeparator() {
  return <span className="store-app-meta-sep">·</span>;
}

/** 项目地址 / 作者都缺省时不渲染（避免卡片出现空行） */
export default function AppMetaLine({ app }: { app: StoreAppItem }) {
  const projectURL = normalizeExternalURL(app.project_url);
  const author = (app.project_author || app.author || "").trim();
  // 作者主页缺省时不可点击（避免指向与项目地址重复或无效的链接）
  const authorURL = normalizeExternalURL(app.project_author_url);
  if (!projectURL && !author) {
    return null;
  }
  return (
    <Typography.Paragraph
      className="store-app-meta"
      type="secondary"
      ellipsis={{ rows: 1, tooltip: projectURL || undefined }}
    >
      {projectURL ? (
        <a
          href={projectURL}
          target="_blank"
          rel="noreferrer noopener"
          title={`打开项目地址：${projectURL}`}
          onClick={(e) => e.stopPropagation()}
        >
          <LinkOutlined /> 项目地址
        </a>
      ) : null}
      {projectURL && author ? <MetaSeparator /> : null}
      {author && authorURL ? (
        <a
          href={authorURL}
          target="_blank"
          rel="noreferrer noopener"
          title={`打开作者主页：${authorURL}`}
          onClick={(e) => e.stopPropagation()}
        >
          <UserOutlined /> {author}
        </a>
      ) : null}
      {author && !authorURL ? (
        <span title={author}>
          <UserOutlined /> {author}
        </span>
      ) : null}
    </Typography.Paragraph>
  );
}
