import { Icon } from './Icons';
import { FEATURES, type Feature } from '@/data/features';
import { MODULES } from '@/data/modules';

/** 宽卡片的补充视觉：商店应用 / 加速链路 / 引擎 / 远程桌面 / SSH 守护 / 任务 / 部署形态 */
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
  if (feature.visual === 'desktop') {
    return (
      <div className="feat-desktop">
        <div className="feat-desktop-bar">
          <span className="feat-desktop-dots" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <span className="mono">宿主机桌面 · display :0</span>
          <span className="feat-desktop-live">
            <i />
            已连接
          </span>
        </div>
        <div className="feat-desktop-screen">
          <span className="feat-desktop-chip">键鼠直通</span>
          <span className="feat-desktop-chip">双向剪贴板</span>
          <span className="feat-desktop-chip">一次性票据 · 60s</span>
          <span className="feat-desktop-chip">IP 白名单</span>
        </div>
      </div>
    );
  }
  if (feature.visual === 'sshguard') {
    return (
      <div className="feat-visual">
        {['sshd 运行中', '22 端口监听', '配置完整性'].map((t) => (
          <span className="feat-guard-ok" key={t}>
            <Icon name="check" size={12} />
            {t}
          </span>
        ))}
        <span className="feat-guard-stat mono">监控 1,284 周期 · 恢复 2 次 · 最近检查 12:04:31</span>
      </div>
    );
  }
  if (feature.visual === 'systemd') {
    return (
      <div className="feat-visual">
        {['服务启停', '开机自启', 'journal 日志', '.timer 调度'].map((f) => (
          <span className="feat-file" key={f}>
            {f}
          </span>
        ))}
      </div>
    );
  }
  if (feature.visual === 'tasks') {
    return (
      <div className="feat-visual">
        {['后台任务', '实时进度', '强制终止', '在线升级'].map((f) => (
          <span className="feat-file" key={f}>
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
            开放商店、大陆网络加速、多引擎自由、故障时仍可用的终端与远程桌面、SSH 守护与多网关并存，不是插件或教程里的手动步骤，而是核心链路。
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
