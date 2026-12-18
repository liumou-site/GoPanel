export interface DemoService {
  id: string;
  name: string;
  short: string;
  port: number;
  color: string;
  running: boolean;
  rate: string;
}

export const DEMO_SERVICES: DemoService[] = [
  { id: 'nginx', name: 'Nginx 网关', short: 'NG', port: 443, color: 'var(--mod-web)', running: true, rate: '3 个站点' },
  { id: 'mysql', name: 'MySQL 8.4', short: 'MY', port: 3306, color: 'var(--mod-db)', running: true, rate: '2 个数据库' },
  { id: 'redis', name: 'Redis 7', short: 'RD', port: 6379, color: 'var(--mod-cert)', running: true, rate: '缓存 · 正常' },
  { id: 'sharego', name: 'share-go', short: 'SH', port: 12307, color: 'var(--mod-container)', running: true, rate: 'Docker · 运行中' },
  { id: 'runnergo', name: 'runner-go', short: 'RG', port: 8080, color: 'var(--mod-store)', running: true, rate: 'Docker · 运行中' },
];

export interface DemoApp {
  name: string;
  type: string;
  version: string;
  source: string;
  state: string;
  tone: 'ok' | 'info' | 'warn';
}

export const DEMO_APPS: DemoApp[] = [
  { name: 'share-go', type: 'docker', version: 'v0.12.7', source: 'PanelStore · 官方源', state: '运行中', tone: 'ok' },
  { name: 'runner-go', type: 'docker', version: 'v1.3.0', source: '仓库自注册', state: '运行中', tone: 'ok' },
  { name: 'NetConverge', type: 'docker', version: 'v1.0.132', source: 'PanelStore · 官方源', state: '运行中', tone: 'ok' },
  { name: 'MirrorRelay', type: 'binary', version: 'v0.8.2', source: '本地目录源', state: '已安装', tone: 'info' },
];

export interface DemoSite {
  domain: string;
  gateway: string;
  cert: string;
  upstream: string;
  state: string;
  tone: 'ok' | 'info' | 'warn';
}

export const DEMO_SITES: DemoSite[] = [
  { domain: 'panel.example.com', gateway: 'Nginx', cert: '云厂商签发', upstream: '127.0.0.1:12395', state: '运行中', tone: 'ok' },
  { domain: 'files.example.com', gateway: 'Caddy', cert: 'ACME 自动续签', upstream: '127.0.0.1:12307', state: '运行中', tone: 'ok' },
  { domain: 'ci.example.com', gateway: 'OpenResty', cert: '私有 CA', upstream: '127.0.0.1:8080', state: '已启用', tone: 'info' },
  { domain: 'demo.example.com', gateway: 'Nginx', cert: '待签发', upstream: '127.0.0.1:3000', state: '已停用', tone: 'warn' },
];

/** 生成确定性的负载曲线，避免每次渲染抖动 */
export function trafficSeries(seed: number, count = 36, base = 40, amp = 34): number[] {
  const out: number[] = [];
  for (let i = 0; i < count; i += 1) {
    const wave = Math.sin((i + seed) * 0.55) * amp + Math.sin((i + seed) * 0.21) * amp * 0.5;
    const jitter = ((i * 9301 + seed * 49297) % 233280) / 233280 - 0.5;
    out.push(Math.max(6, Math.min(100, base + wave + jitter * 22)));
  }
  return out;
}
