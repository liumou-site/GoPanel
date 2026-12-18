import { useReveal } from '@/hooks/useReveal';
import { useTheme } from '@/hooks/useTheme';
import { Nav } from '@/components/Nav';
import { Hero } from '@/components/Hero';
import { Stats } from '@/components/Stats';
import { ConsoleDemo } from '@/components/ConsoleDemo';
import { Features } from '@/components/Features';
import { Modules } from '@/components/Modules';
import { Deploy } from '@/components/Deploy';
import { Faq } from '@/components/Faq';
import { FinalCta } from '@/components/FinalCta';
import { Footer } from '@/components/Footer';

export default function App() {
  const [theme, toggleTheme] = useTheme();
  useReveal();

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
        <Deploy />
        <Faq />
        <FinalCta />
      </main>
      <Footer />
    </>
  );
}
