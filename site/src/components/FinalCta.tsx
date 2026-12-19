import { CodeBlock } from './CodeBlock';
import { Icon } from './Icons';
import { CnbLogo } from './CnbLogo';
import { INSTALL_CMD, SITE } from '@/data/site';

export function FinalCta() {
  return (
    <section className="section cta-section" aria-labelledby="cta-title">
      <div className="container">
        <div className="cta-panel glass reveal">
          <span className="cta-glow" aria-hidden="true" />
          <span className="kicker">现在开始</span>
          <h2 className="cta-title" id="cta-title">
            把服务器运维，
            <br />
            收进一个浏览器标签页。
          </h2>
          <p className="cta-desc">
            一条命令装好，单二进制交付，数据始终在你自己手里。开源、透明、持续迭代。
          </p>

          <div className="cta-code">
            <CodeBlock title="终端 — 一键安装" code={INSTALL_CMD} compact />
          </div>

          <div className="cta-actions">
            <a className="btn btn-ghost" href={SITE.repo} target="_blank" rel="noreferrer noopener">
              <CnbLogo size={16} />
              在 CNB 查看源码
            </a>
            <a className="btn btn-ghost" href={SITE.docs} target="_blank" rel="noreferrer noopener">
              阅读完整文档
              <Icon name="external" size={14} />
            </a>
          </div>
        </div>
      </div>
    </section>
  );
}
