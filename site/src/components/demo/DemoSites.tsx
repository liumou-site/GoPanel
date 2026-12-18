import { DEMO_SITES } from '@/data/demo';

/** 网关站点页：多网关、证书与上游状态 */
export function DemoSites() {
  return (
    <div className="demo-view">
      <div className="demo-panel-head demo-panel-head--page">
        <div>
          <h3>网关站点</h3>
          <p>Nginx / OpenResty / Caddy 同屏管理，配置语法失败自动回滚。</p>
        </div>
        <span className="demo-badge is-ok">4 个站点</span>
      </div>

      <div className="demo-table-wrap">
        <table className="demo-table">
          <thead>
            <tr>
              <th>域名</th>
              <th>网关</th>
              <th>证书</th>
              <th>上游</th>
              <th>状态</th>
            </tr>
          </thead>
          <tbody>
            {DEMO_SITES.map((s) => (
              <tr key={s.domain}>
                <td>
                  <strong className="mono">{s.domain}</strong>
                </td>
                <td>{s.gateway}</td>
                <td>{s.cert}</td>
                <td>
                  <span className="mono">{s.upstream}</span>
                </td>
                <td>
                  <span className={`demo-tag is-${s.tone}`}>{s.state}</span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
