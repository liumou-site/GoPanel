import { Icon } from './Icons';
import { MODULES } from '@/data/modules';

export function Modules() {
  return (
    <section className="section" id="modules" aria-labelledby="modules-title">
      <div className="container">
        <div className="section-head reveal">
          <span className="kicker">模块</span>
          <h2 className="section-title" id="modules-title">
            六大模块，一个面板全部纳管。
          </h2>
          <p className="section-desc">
            站点、证书、DNS、数据库、容器与服务器运维不再各管一摊；从日常发布到故障应急，打开同一个管理台就能处理。
          </p>
        </div>

        <div className="mod-grid">
          {MODULES.map((m, i) => (
            <article
              key={m.id}
              className="mod-card glass reveal"
              style={{ ['--mc' as string]: m.color, ['--reveal-delay' as string]: `${i * 70}ms` }}
            >
              <div className="mod-head">
                <span className="mod-badge">
                  <i />
                  {m.name}
                </span>
                <span className="mod-meta mono">{m.meta}</span>
              </div>

              <p className="mod-desc">{m.desc}</p>

              <ul className="mod-points">
                {m.points.map((pt) => (
                  <li key={pt}>
                    <Icon name="check" size={14} />
                    {pt}
                  </li>
                ))}
              </ul>

              <code className="mod-hint mono">{m.hint}</code>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
