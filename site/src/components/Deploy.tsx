import { useState } from 'react';
import { CodeBlock } from './CodeBlock';
import { Icon } from './Icons';
import { ReleaseDownloads } from './ReleaseDownloads';
import { DEPLOY_FORMS, DEPLOY_TABS } from '@/data/deploy';
import { SITE } from '@/data/site';
import { useLatestRelease } from '@/hooks/useLatestRelease';

export function Deploy() {
  const [active, setActive] = useState(DEPLOY_TABS[0].id);
  const tab = DEPLOY_TABS.find((t) => t.id === active) ?? DEPLOY_TABS[0];
  const { release, loading } = useLatestRelease();
  const isDownload = tab.id === 'download';

  return (
    <section className="section" id="deploy" aria-labelledby="deploy-title">
      <div className="container">
        <div className="section-head reveal">
          <span className="kicker">部署</span>
          <h2 className="section-title" id="deploy-title">
            一条命令，装好整台面板。
          </h2>
          <p className="section-desc">
            前端已内嵌进单个二进制，SQLite 默认零外部依赖。装好后浏览器打开
            <span className="mono deploy-port">https://服务器IP:12395</span>，跟着安装向导设置管理员即可。
          </p>
          {release && (
            <a className="deploy-version" href={release.releaseUrl} target="_blank" rel="noopener noreferrer">
              <i aria-hidden="true" />
              最新版 <span className="mono">{release.tag}</span>
              <Icon name="external" size={12} />
            </a>
          )}
        </div>

        <div className="deploy-panel glass reveal">
          <div className="deploy-tabs" role="tablist" aria-label="部署方式">
            {DEPLOY_TABS.map((t) => (
              <button
                key={t.id}
                role="tab"
                aria-selected={active === t.id}
                className={`deploy-tab ${active === t.id ? 'is-active' : ''}`}
                onClick={() => setActive(t.id)}
              >
                {t.label}
              </button>
            ))}
          </div>

          {isDownload ? (
            <ReleaseDownloads release={release} loading={loading} />
          ) : (
            <div className="deploy-body">
              <div className="deploy-commands">
                {tab.commands.map((cmd) => (
                  <div className="deploy-command" key={cmd.label}>
                    <span className="deploy-command-label">{cmd.label}</span>
                    <CodeBlock title={cmd.file} code={cmd.code} compact />
                  </div>
                ))}
              </div>
              <div className="deploy-notes">
                <h3>{tab.label}</h3>
                <ul>
                  {tab.notes.map((n) => (
                    <li key={n}>
                      <Icon name="check" size={15} />
                      <span>{n}</span>
                    </li>
                  ))}
                </ul>
                <div className="deploy-links">
                  <a href={SITE.releases} target="_blank" rel="noreferrer noopener">
                    查看全部 Release <Icon name="external" size={13} />
                  </a>
                  <a href={SITE.quickstart} target="_blank" rel="noreferrer noopener">
                    完整部署文档 <Icon name="external" size={13} />
                  </a>
                </div>
              </div>
            </div>
          )}
        </div>

        <div className="deploy-forms">
          {DEPLOY_FORMS.map((f, i) => (
            <div
              key={f.name}
              className="deploy-form glass reveal"
              style={{ ['--reveal-delay' as string]: `${i * 60}ms` }}
            >
              <div className="deploy-form-top">
                <strong>{f.name}</strong>
                <span className="mono">{f.meta}</span>
              </div>
              <p>{f.detail}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
