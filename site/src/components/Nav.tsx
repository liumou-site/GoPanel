import { useEffect, useState } from 'react';
import { Icon } from './Icons';
import { CnbLogo } from './CnbLogo';
import { SITE } from '@/data/site';

const LINKS = [
  { href: '#demo', label: '在线演示' },
  { href: '#features', label: '能力' },
  { href: '#modules', label: '模块' },
  { href: '#comparison', label: '对比' },
  { href: '#deploy', label: '部署' },
  { href: '#faq', label: '常见问题' },
  { href: SITE.docs, label: '文档', external: true },
  { href: SITE.stats, label: '安装统计', external: true },
];

interface NavProps {
  theme: 'dark' | 'light';
  onToggleTheme: () => void;
}

export function Nav({ theme, onToggleTheme }: NavProps) {
  const [open, setOpen] = useState(false);
  const [scrolled, setScrolled] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 12);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  const close = () => setOpen(false);

  return (
    <header className={`nav-wrap ${scrolled ? 'is-scrolled' : ''}`}>
      <nav className="nav glass" aria-label="主导航">
        <a className="nav-brand" href="#top" onClick={close}>
          <img src="/logo.svg" alt="" width="32" height="32" />
          <span>GoPanel</span>
        </a>

        <div className={`nav-links ${open ? 'is-open' : ''}`}>
          {LINKS.map((l) => (
            <a
              key={l.href}
              href={l.href}
              onClick={close}
              {...('external' in l && l.external ? { target: '_blank', rel: 'noreferrer noopener' } : {})}
            >
              {l.label}
            </a>
          ))}
        </div>

        <div className="nav-actions">
          <a
            className="nav-repo"
            href={SITE.repo}
            target="_blank"
            rel="noreferrer noopener"
            aria-label="在 CNB 查看 GoPanel 源码"
          >
            <CnbLogo size={15} />
            <span>CNB</span>
          </a>
          <button
            className="icon-btn nav-theme"
            onClick={onToggleTheme}
            aria-label={theme === 'dark' ? '切换到亮色主题' : '切换到暗色主题'}
            title={theme === 'dark' ? '切换到亮色主题' : '切换到暗色主题'}
          >
            <Icon name={theme === 'dark' ? 'sun' : 'moon'} size={17} />
          </button>
          <a className="btn btn-primary btn-sm nav-cta" href="#deploy">
            开始安装
          </a>
          <button
            className="icon-btn nav-menu"
            onClick={() => setOpen((v) => !v)}
            aria-label={open ? '关闭菜单' : '打开菜单'}
            aria-expanded={open}
          >
            <Icon name={open ? 'close' : 'menu'} size={18} />
          </button>
        </div>
      </nav>
    </header>
  );
}
