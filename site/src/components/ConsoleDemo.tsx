import { useState } from 'react';
import { Icon, type IconName } from './Icons';
import { DEMO_SERVICES, type DemoService } from '@/data/demo';
import { DemoOverview } from './demo/DemoOverview';
import { DemoContainers } from './demo/DemoContainers';
import { DemoStore } from './demo/DemoStore';
import { DemoSites } from './demo/DemoSites';
import { DemoTerminal } from './demo/DemoTerminal';

type TabId = 'overview' | 'containers' | 'store' | 'sites' | 'terminal';

const TABS: { id: TabId; label: string; icon: IconName }[] = [
  { id: 'overview', label: '概览', icon: 'chart' },
  { id: 'containers', label: '容器与服务', icon: 'layers' },
  { id: 'store', label: '应用商店', icon: 'box' },
  { id: 'sites', label: '网关站点', icon: 'shield' },
  { id: 'terminal', label: '宿主机终端', icon: 'key' },
];

/** 官网演示台：模拟 GoPanel 管理台的真实结构，可切换页签、启停服务 */
export function ConsoleDemo() {
  const [tab, setTab] = useState<TabId>('containers');
  const [services, setServices] = useState<DemoService[]>(DEMO_SERVICES);

  const runningCount = services.filter((s) => s.running).length;

  const toggleService = (id: string) => {
    setServices((prev) => prev.map((s) => (s.id === id ? { ...s, running: !s.running } : s)));
  };

  const startAll = () => {
    setServices((prev) => prev.map((s) => ({ ...s, running: true })));
  };

  return (
    <section className="section demo-section" id="demo" aria-labelledby="demo-title">
      <div className="container">
        <div className="section-head center reveal">
          <span className="kicker">在线演示</span>
          <h2 className="section-title" id="demo-title">
            把管理台，直接搬到你面前。
          </h2>
          <p className="section-desc">
            按 GoPanel 管理台的真实结构做了一个可交互的演示：切换侧边栏、停止或启动服务、逛应用商店与网关站点，都可以点点看。
          </p>
        </div>

        <div className="console glass reveal">
          <div className="console-bar">
            <span className="dots" aria-hidden="true">
              <i />
              <i />
              <i />
            </span>
            <div className="console-url">
              <Icon name="lock" size={13} />
              <span className="mono">https://192.168.1.10:12395</span>
            </div>
            <span className="console-conn">自签名 HTTPS · 已连接</span>
          </div>

          <div className="console-body">
            <aside className="console-side">
              <div className="console-brand">
                <img src="/logo.svg" alt="" width="28" height="28" />
                <div>
                  <strong>GoPanel</strong>
                  <span>管理台</span>
                </div>
              </div>

              <div className="console-tabs" role="tablist" aria-label="演示页签">
                {TABS.map((t) => (
                  <button
                    key={t.id}
                    role="tab"
                    aria-selected={tab === t.id}
                    className={`console-tab ${tab === t.id ? 'is-active' : ''}`}
                    onClick={() => setTab(t.id)}
                  >
                    <Icon name={t.icon} size={16} />
                    {t.label}
                  </button>
                ))}
              </div>

              <div className="console-user">
                <span className="avatar">A</span>
                <div>
                  <strong>admin</strong>
                  <span>管理员</span>
                </div>
              </div>
            </aside>

            <div className="console-main">
              {tab === 'overview' && <DemoOverview services={services} runningCount={runningCount} />}
              {tab === 'containers' && (
                <DemoContainers services={services} onToggle={toggleService} onStartAll={startAll} />
              )}
              {tab === 'store' && <DemoStore />}
              {tab === 'sites' && <DemoSites />}
              {tab === 'terminal' && <DemoTerminal />}
            </div>
          </div>
        </div>

        <p className="console-note">演示界面为官网模拟，数据为示例值；实际管理台以安装后的版本为准。</p>
      </div>
    </section>
  );
}
