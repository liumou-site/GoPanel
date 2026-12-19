import { Icon } from './Icons';
import { CnbLogo } from './CnbLogo';
import { CodeBlock } from './CodeBlock';
import { INSTALL_CMD, SITE } from '@/data/site';

const META = ['完全免费 · AGPL-3.0', 'Linux amd64 / arm64', '单二进制交付', 'SQLite 零依赖'];

export function Hero() {
  return (
    <section className="hero" id="top" aria-labelledby="hero-title">
      <div className="container hero-inner">
        <a className="hero-badge reveal" href={SITE.docs} target="_blank" rel="noreferrer noopener">
          <span className="chip-dot" />
          面向站长与运维的开源服务器面板
          <Icon name="arrow" size={14} />
        </a>

        <h1 className="hero-title reveal" id="hero-title" style={{ ['--reveal-delay' as string]: '60ms' }}>
          一个面板，
          <br />
          管好<span className="grad-text">整台服务器</span>
        </h1>

        <p className="hero-lead reveal" style={{ ['--reveal-delay' as string]: '120ms' }}>
          GoPanel 把站点、SSL 证书、DNS、数据库、多容器引擎、应用商店与服务器运维装进同一个管理台。
          不用记满屏命令，也不用装一堆互不相干的工具 —— 打开浏览器，一台服务器尽在掌握。
        </p>

        <div className="hero-cta reveal" style={{ ['--reveal-delay' as string]: '180ms' }}>
          <a className="btn btn-primary" href="#deploy">
            一键安装
            <Icon name="arrow" size={17} />
          </a>
          <a className="btn btn-ghost" href={SITE.repo} target="_blank" rel="noreferrer noopener">
            <CnbLogo size={16} />
            在 CNB 查看源码
          </a>
        </div>

        <ul className="hero-meta reveal" style={{ ['--reveal-delay' as string]: '220ms' }}>
          {META.map((m) => (
            <li key={m}>{m}</li>
          ))}
        </ul>

        <div className="hero-terminal reveal" style={{ ['--reveal-delay' as string]: '260ms' }}>
          <CodeBlock title="终端 — 一键安装" code={INSTALL_CMD} />
          <p className="hero-terminal-note">
            自动识别架构 · 校验 SHA256 · 注册 systemd 服务并启动 · 默认 HTTPS 端口 <span className="mono">12395</span>
          </p>
        </div>
      </div>
    </section>
  );
}
