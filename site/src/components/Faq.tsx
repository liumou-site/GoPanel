import { useState } from 'react';
import { Icon } from './Icons';
import { FAQS } from '@/data/faq';
import { SITE } from '@/data/site';

export function Faq() {
  const [open, setOpen] = useState<number | null>(0);

  return (
    <section className="section" id="faq" aria-labelledby="faq-title">
      <div className="container faq-layout">
        <div className="section-head faq-head reveal">
          <span className="kicker">常见问题</span>
          <h2 className="section-title" id="faq-title">
            你可能还想知道。
          </h2>
          <p className="section-desc">
            更多排错、高级配置和开发者文档都在官网文档里。找不到答案？直接到 CNB 提 Issue。
          </p>
          <div className="faq-links">
            <a className="btn btn-ghost btn-sm" href={SITE.docs} target="_blank" rel="noreferrer noopener">
              阅读完整文档
              <Icon name="external" size={14} />
            </a>
            <a className="btn btn-ghost btn-sm" href={SITE.repo} target="_blank" rel="noreferrer noopener">
              前往 CNB 仓库
              <Icon name="external" size={14} />
            </a>
          </div>
        </div>

        <div className="faq-list reveal">
          {FAQS.map((item, i) => {
            const isOpen = open === i;
            return (
              <div key={item.q} className={`faq-item ${isOpen ? 'is-open' : ''}`}>
                <button
                  className="faq-q"
                  onClick={() => setOpen(isOpen ? null : i)}
                  aria-expanded={isOpen}
                  aria-controls={`faq-panel-${i}`}
                >
                  <span>{item.q}</span>
                  <Icon name="chevron" size={18} />
                </button>
                {isOpen && (
                  <div className="faq-a" id={`faq-panel-${i}`}>
                    {item.a.map((p) => (
                      <p key={p}>{p}</p>
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}