const STATS = [
  { num: '5', unit: '种容器引擎', note: 'Docker · Kiri · Podman · nerdctl · LXC 同屏纳管' },
  { num: '3', unit: '种网关', note: 'Nginx · OpenResty · Caddy 并排切换与回滚' },
  { num: '1', unit: '个二进制', note: 'React 前端 go:embed 内嵌，拷贝即运行' },
  { num: '0', unit: '默认密码', note: '首次访问引导创建管理员，SQLite 零外部依赖' },
];

export function Stats() {
  return (
    <section className="stats container" aria-label="GoPanel 一览">
      <div className="stats-grid glass reveal">
        {STATS.map((s) => (
          <div className="stat" key={s.unit}>
            <div className="stat-num">
              {s.num}
              <span>{s.unit}</span>
            </div>
            <p className="stat-note">{s.note}</p>
          </div>
        ))}
      </div>
    </section>
  );
}
