import { Icon } from './Icons';
import { FEATURES, type Feature } from '@/data/features';
import { MODULES } from '@/data/modules';

/** 宽卡片的补充视觉：商店应用 / 加速链路 / 引擎 / 部署形态 */
function FeatureVisual({ feature }: { feature: Feature }) {
  if (feature.visual === 'store') {
    return (
      <div className="feat-visual">
        {MODULES.filter((m) => ['store', 'web', 'container', 'database'].includes(m.id)).map((m) => (
          <span className="feat-proto" key={m.id} style={{ ['--pc' as string]: m.color }}>
            <i />
            {m.name}
            <em className="mono">{m.meta}</em>
          </span>
        ))}
      </div>
    );
  }
  if (feature.visual === 'network') {
    return (
      <div className="feat-visual feat-steps">
        <span>
          <b>1</b> 镜像多站竞速
        </span>
        <span>
          <b>2</b> Release 测速择优
        </span>
        <span>
          <b>3</b> 云厂商证书直签
        </span>
      </div>
    );
  }
  if (feature.visual === 'engines') {
    return (
      <div className="feat-visual">
        {['Docker', 'Kiri', 'Podman', 'nerdctl', 'LXC'].map((f) => (
          <span className="feat-file mono" key={f}>
            {f}
          </span>
        ))}
      </div>
    );
  }
  if (feature.visual === 'deploy') {
    return (
      <div className="feat-visual">
        {['单二进制', 'go:embed', 'React 19 + antd 6', 'SQLite'].map((f) => (
          <span className="feat-file" key={f}>
            {f}
          </span>
        ))}
      </div>
    );
  }
  return null;
}

export function Features() {
  return (
    <section className="section" id="features" aria-labelledby="features-title">
      <div className="container">
        <div className="section-head reveal">
          <span className="kicker">能力</span>
          <h2 className="section-title" id="features-title">
            主流面板没做完的事，这里做完了。
          </h2>
          <p className="section-desc">
            开放商店、大陆网络加速、多引擎自由、故障时仍可用的终端与多网关并存，不是插件或教程里的手动步骤，而是核心链路。
          </p>
        </div>

        <div className="feat-grid">
          {FEATURES.map((f, i) => (
            <article
              key={f.title}
              className={`feat-card glass reveal ${f.wide ? 'is-wide' : ''}`}
              style={{ ['--reveal-delay' as string]: `${(i % 4) * 60}ms` }}
            >
              <div className="feat-top">
                <span className="feat-icon">
                  <Icon name={f.icon} size={20} />
                </span>
                {f.tag && <span className="feat-tag">{f.tag}</span>}
              </div>
              <h3>{f.title}</h3>
              <p>{f.desc}</p>
              <FeatureVisual feature={f} />
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
