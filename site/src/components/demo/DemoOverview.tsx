import { trafficSeries } from '@/data/demo';
import { TrafficChart } from '../TrafficChart';
import type { DemoService } from '@/data/demo';

interface DemoOverviewProps {
  services: DemoService[];
  runningCount: number;
}

/** 概览页：资源数字 + 负载曲线 + 服务状态 */
export function DemoOverview({ services, runningCount }: DemoOverviewProps) {
  const series = trafficSeries(3);
  return (
    <div className="demo-view">
      <div className="demo-stats">
        <div className="demo-stat">
          <span>运行服务</span>
          <strong>
            {runningCount} / {services.length}
          </strong>
          <em>全部由面板纳管</em>
        </div>
        <div className="demo-stat">
          <span>网关站点</span>
          <strong>4</strong>
          <em>Nginx 2 · Caddy 1 · OpenResty 1</em>
        </div>
        <div className="demo-stat">
          <span>数据库实例</span>
          <strong>3</strong>
          <em>MySQL 2 · Redis 1</em>
        </div>
        <div className="demo-stat">
          <span>镜像冷启动</span>
          <strong>5.9 s</strong>
          <em>多站并发竞速</em>
        </div>
      </div>

      <div className="demo-split">
        <div className="demo-panel">
          <div className="demo-panel-head">
            <h4>实时负载</h4>
            <span className="demo-chip">最近 1 分钟</span>
          </div>
          <TrafficChart values={series} height={150} />
        </div>
        <div className="demo-panel">
          <div className="demo-panel-head">
            <h4>服务状态</h4>
            <span className="demo-chip">端口</span>
          </div>
          <ul className="demo-mini-list">
            {services.map((s) => (
              <li key={s.id}>
                <i className="dot" style={{ background: s.color }} />
                <span>{s.name}</span>
                <span className="mono">{s.port}</span>
                <b className={s.running ? 'is-ok' : 'is-off'}>{s.running ? '运行中' : '已停止'}</b>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </div>
  );
}
