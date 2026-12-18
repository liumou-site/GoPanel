import { useEffect, useState } from 'react';
import { useReveal } from '@/hooks/useReveal';
import { useTheme } from '@/hooks/useTheme';
import { Nav } from '@/components/Nav';
import { Hero } from '@/components/Hero';
import { Stats } from '@/components/Stats';
import { ConsoleDemo } from '@/components/ConsoleDemo';
import { Features } from '@/components/Features';
import { Modules } from '@/components/Modules';
import { Comparison } from '@/components/Comparison';
import { Deploy } from '@/components/Deploy';
import { Faq } from '@/components/Faq';
import { FinalCta } from '@/components/FinalCta';
import { Footer } from '@/components/Footer';
import { DocsPage } from '@/components/DocsPage';

/** 文档采用 hash 路由，静态托管无需服务端 rewrite；落地页锚点保持原样。 */
function useDocRoute(): string | null {
  const [hash, setHash] = useState(() => window.location.hash);
  useEffect(() => {
    const onChange = () => setHash(window.location.hash);
    window.addEventListener('hashchange', onChange);
    return () => window.removeEventListener('hashchange', onChange);
  }, []);
  const path = decodeURIComponent(hash.replace(/^#/, ''));
  if (!path.startsWith('/docs')) return null;
  return path.replace(/^\/docs\/?/, '') || 'index';
}

export default function App() {
  const [theme, toggleTheme] = useTheme();
  useReveal();
  const docSlug = useDocRoute();

  if (docSlug !== null) return <DocsPage slug={docSlug} />;

  return (
    <>
      <a className="skip-link" href="#main">
        跳到主要内容
      </a>
      <Nav theme={theme} onToggleTheme={toggleTheme} />
      <main id="main">
        <Hero />
        <Stats />
        <ConsoleDemo />
        <Features />
        <Modules />
        <Comparison />
        <Deploy />
        <Faq />
        <FinalCta />
      </main>
      <Footer />
    </>
  );
}
