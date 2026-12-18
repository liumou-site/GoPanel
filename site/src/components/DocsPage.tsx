import { useEffect, useMemo, useState } from 'react';
import { DOC_GROUPS, DOC_LIST, DOC_TITLES, DOCS } from '@/data/docs';
import { SITE } from '@/data/site';
import { renderMarkdown } from '@/utils/markdown';
import '@/styles/docs.css';

function DocsHome() {
  return (
    <>
      <div className="docs-hero">
        <span className="docs-eyebrow">GoPanel 使用文档</span>
        <h1>一个面板，管好整台服务器</h1>
        <p>
          从一键安装到站点、证书、容器、数据库与服务器运维的完整说明。内容随代码维护，与当前实现同步。
        </p>
        <div className="docs-hero-actions">
          <a className="docs-btn primary" href="#/docs/deploy/quickstart">
            快速上手
          </a>
          <a className="docs-btn" href={`${SITE.repo}`} target="_blank" rel="noreferrer">
            CNB 仓库
          </a>
        </div>
      </div>
      <div className="doc-card-grid">
        {DOC_GROUPS.map((group) => (
          <section className="doc-card" key={group.title}>
            <h2>{group.title}</h2>
            <ul>
              {group.items.map((item) => (
                <li key={item.slug}>
                  <a href={`#/docs/${item.slug}`}>{item.title}</a>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </>
  );
}

export function DocsPage({ slug }: { slug: string }) {
  const [query, setQuery] = useState('');
  useEffect(() => {
    window.scrollTo({ top: 0 });
    setQuery('');
  }, [slug]);

  const body = useMemo(() => {
    if (slug === 'index') return '';
    const source = DOCS[slug];
    return source ? renderMarkdown(source) : '';
  }, [slug]);
  const found = slug === 'index' || Boolean(DOCS[slug]);
  const position = DOC_LIST.findIndex((item) => item.slug === slug);
  const prev = position > 0 ? DOC_LIST[position - 1] : null;
  const next = position >= 0 && position < DOC_LIST.length - 1 ? DOC_LIST[position + 1] : null;
  const needle = query.trim().toLowerCase();
  const groups = needle
    ? DOC_GROUPS.map((group) => ({
        ...group,
        items: group.items.filter((item) => `${item.title} ${item.slug}`.toLowerCase().includes(needle)),
      })).filter((group) => group.items.length)
    : DOC_GROUPS;

  return (
    <div className="docs-shell">
      <header className="docs-topbar">
        <a className="docs-brand" href="#/docs/index">
          <span className="docs-brand-mark">G</span>
          GoPanel 文档
        </a>
        <nav className="docs-topnav">
          <a href="#/">返回官网</a>
          <a href={SITE.repo} target="_blank" rel="noreferrer">
            源码
          </a>
          <a href={`${SITE.repo}/-/issues`} target="_blank" rel="noreferrer">
            反馈
          </a>
        </nav>
      </header>
      <div className="docs-layout">
        <aside className="docs-sidebar">
          <label className="docs-search">
            <span aria-hidden="true">⌕</span>
            <input
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="搜索文档标题"
              aria-label="搜索文档标题"
            />
          </label>
          <nav aria-label="文档目录">
            {groups.map((group) => (
              <div className="docs-group" key={group.title}>
                <h3>{group.title}</h3>
                <ul>
                  {group.items.map((item) => (
                    <li key={item.slug}>
                      <a
                        href={`#/docs/${item.slug}`}
                        className={item.slug === slug ? 'active' : undefined}
                        aria-current={item.slug === slug ? 'page' : undefined}
                      >
                        {item.title}
                      </a>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
            {!groups.length && <p className="docs-empty">没有匹配的文档</p>}
          </nav>
        </aside>
        <article className="docs-content">
          {!found ? (
            <div className="docs-missing">
              <h1>文档不存在</h1>
              <p>没有找到 “{slug}”，可以从左侧目录重新选择。</p>
            </div>
          ) : slug === 'index' ? (
            <DocsHome />
          ) : (
            <>
              <div className="docs-breadcrumb">
                <a href="#/docs/index">文档</a>
                <span>/</span>
                <span>{DOC_TITLES[slug] ?? slug}</span>
              </div>
              <div className="doc-body" dangerouslySetInnerHTML={{ __html: body }} />
              <nav className="docs-pager" aria-label="上一篇下一篇">
                {prev ? (
                  <a href={`#/docs/${prev.slug}`}>
                    <span>上一篇</span>
                    <strong>{prev.title}</strong>
                  </a>
                ) : (
                  <span />
                )}
                {next ? (
                  <a href={`#/docs/${next.slug}`}>
                    <span>下一篇</span>
                    <strong>{next.title}</strong>
                  </a>
                ) : (
                  <span />
                )}
              </nav>
            </>
          )}
        </article>
      </div>
    </div>
  );
}
