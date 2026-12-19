import { Icon } from './Icons';
import { SITE } from '@/data/site';

const COLUMNS = [
  {
    title: '产品',
    links: [
      { label: '在线演示', href: '#demo' },
      { label: '能力', href: '#features' },
      { label: '模块', href: '#modules' },
      { label: '选型对比', href: '#comparison' },
      { label: '部署方式', href: '#deploy' },
    ],
  },
  {
    title: '资源',
    links: [
      { label: '官网文档', href: SITE.docs, external: true },
      { label: '安装统计', href: SITE.stats, external: true },
      { label: 'CNB 仓库', href: SITE.repo, external: true },
      { label: 'Release 下载', href: SITE.releases, external: true },
      { label: '应用商店文档', href: SITE.store, external: true },
    ],
  },
];

export function Footer() {
  return (
    <footer className="footer">
      <div className="container">
        <div className="footer-top">
          <div className="footer-brand">
            <a className="footer-logo" href="#top">
              <img src="/logo.svg" alt="" width="36" height="36" />
              <span>GoPanel</span>
            </a>
            <p>面向站长与运维的 Web 服务管理面板。站点、证书、DNS、数据库、容器与服务器运维，一个面板全部搞定。</p>
            <div className="pill-row">
              <span className="chip">
                <span className="chip-dot" /> {SITE.license} 开源
              </span>
              <span className="chip">Go + React 构建</span>
            </div>
          </div>

          {COLUMNS.map((col) => (
            <div className="footer-col" key={col.title}>
              <h4>{col.title}</h4>
              <ul>
                {col.links.map((l) => (
                  <li key={l.label}>
                    <a
                      href={l.href}
                      {...('external' in l && l.external
                        ? { target: '_blank', rel: 'noreferrer noopener' }
                        : {})}
                    >
                      {l.label}
                      {'external' in l && l.external && <Icon name="external" size={12} />}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        <div className="footer-bottom">
          <span>© 2026 GoPanel · AGPL-3.0 License</span>
          <span className="footer-meta">
            <a href={SITE.docs} target="_blank" rel="noreferrer noopener">
              官网文档
            </a>
            <i>·</i>
            <a href={SITE.repo} target="_blank" rel="noreferrer noopener">
              cnb.cool/liumou178/GoPanel
            </a>
          </span>
        </div>
      </div>
    </footer>
  );
}
