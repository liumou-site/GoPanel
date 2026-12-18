import { DEMO_APPS } from '@/data/demo';

/** 应用商店页：多商店源与上游版本实况 */
export function DemoStore() {
  return (
    <div className="demo-view">
      <div className="demo-panel-head demo-panel-head--page">
        <div>
          <h3>应用商店</h3>
          <p>仓库即商店：应用在仓库根目录用 gopanel.toml 自注册，版本直接跟随上游镜像 / Git tag。</p>
        </div>
        <span className="demo-badge is-ok">3 个商店源</span>
      </div>

      <div className="demo-table-wrap">
        <table className="demo-table">
          <thead>
            <tr>
              <th>应用</th>
              <th>类型</th>
              <th>版本</th>
              <th>商店来源</th>
              <th>状态</th>
            </tr>
          </thead>
          <tbody>
            {DEMO_APPS.map((a) => (
              <tr key={a.name}>
                <td>
                  <strong>{a.name}</strong>
                </td>
                <td>
                  <span className="mono">{a.type}</span>
                </td>
                <td>
                  <span className="mono">{a.version}</span>
                </td>
                <td>{a.source}</td>
                <td>
                  <span className={`demo-tag is-${a.tone}`}>{a.state}</span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
