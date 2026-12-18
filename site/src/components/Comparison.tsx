import { COMPARISON_ROWS } from '@/data/comparison';
import '@/styles/comparison.css';

/** 与主流面板的路线差异：保留能力边界，避免只讲优势。 */
export function Comparison() {
  return (
    <section className="section" id="comparison" aria-labelledby="comparison-title">
      <div className="container">
        <div className="section-head reveal">
          <span className="kicker">选型对比</span>
          <h2 className="section-title" id="comparison-title">
            和 1Panel / 宝塔面板，差在哪？
          </h2>
          <p className="section-desc">
            三者都能管网站、证书、数据库和服务器。GoPanel 走的是单二进制交付、多引擎 / 多网关并存与开放商店路线，也有明确的能力边界。
          </p>
        </div>

        <div className="comparison-free reveal">
          <strong>完全免费，无收费授权，无功能授权限制。</strong>
          <span>
            没有 Pro / 企业版差异，所有功能对所有用户一致开放；AGPL-3.0 开源，无需购买授权即可使用全部能力。
          </span>
        </div>

        <div className="comparison-scroll reveal">
          <table className="comparison-table">
            <thead>
              <tr>
                <th scope="col">维度</th>
                <th scope="col">GoPanel</th>
                <th scope="col">1Panel</th>
                <th scope="col">宝塔面板</th>
              </tr>
            </thead>
            <tbody>
              {COMPARISON_ROWS.map((row) => (
                <tr key={row.dimension}>
                  <th scope="row">{row.dimension}</th>
                  <td className={row.tone ? `is-${row.tone}` : undefined}>{row.gopanel}</td>
                  <td>{row.onePanel}</td>
                  <td>{row.baota}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <div className="comparison-note reveal">
          <p>
            <strong>能力边界：</strong>GoPanel 不支持源码部署服务（拉取 Git 源码并编译建站）。面板自身可从源码构建，
            但业务服务需要先做成容器镜像、二进制或系统包再交付。若核心需求是源码一键建站，建议选择更匹配的工具。
          </p>
          <a className="comparison-more" href="#/docs/guide/comparison">
            查看完整对比文档
          </a>
        </div>
      </div>
    </section>
  );
}
