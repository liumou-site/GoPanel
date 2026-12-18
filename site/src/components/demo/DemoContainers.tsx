import type { DemoService } from '@/data/demo';

interface DemoContainersProps {
  services: DemoService[];
  onToggle: (id: string) => void;
  onStartAll: () => void;
}

/** 容器与服务页：可点击启停的示例服务 */
export function DemoContainers({ services, onToggle, onStartAll }: DemoContainersProps) {
  const running = services.filter((s) => s.running).length;

  return (
    <div className="demo-view">
      <div className="demo-panel-head demo-panel-head--page">
        <div>
          <h3>容器与服务</h3>
          <p>多引擎同屏纳管，启停、日志与端口操作都在这里完成。</p>
        </div>
        <div className="demo-head-actions">
          <span className={`demo-badge ${running === services.length ? 'is-ok' : 'is-warn'}`}>
            {running} / {services.length} 运行中
          </span>
          <button className="demo-btn" onClick={onStartAll} disabled={running === services.length}>
            全部启动
          </button>
        </div>
      </div>

      <ul className="svc-list">
        {services.map((s) => (
          <li key={s.id} className={`svc-row ${s.running ? '' : 'is-stopped'}`}>
            <span className="svc-icon" style={{ ['--svc-color' as string]: s.color }}>
              {s.short}
            </span>
            <div className="svc-meta">
              <strong>{s.name}</strong>
              <span>
                端口 <span className="mono">{s.port}</span> · {s.running ? s.rate : '未运行'}
              </span>
            </div>
            <span className={`svc-state ${s.running ? 'is-ok' : 'is-off'}`}>
              <i />
              {s.running ? '运行中' : '已停止'}
            </span>
            <button
              className={`demo-btn ${s.running ? 'is-stop' : 'is-start'}`}
              onClick={() => onToggle(s.id)}
              aria-label={`${s.running ? '停止' : '启动'} ${s.name}`}
            >
              {s.running ? '停止' : '启动'}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
