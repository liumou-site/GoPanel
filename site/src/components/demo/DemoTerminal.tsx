const LINES = [
  { prompt: 'root@node01:~#', cmd: 'systemctl is-active sshd', out: 'failed（sshd 已被误配停掉）', warn: true },
  { prompt: 'root@node01:~#', cmd: 'gopanel -service status', out: 'active (running) · HTTPS :12395' },
  { prompt: 'root@node01:~#', cmd: 'curl -sk https://127.0.0.1:12395/healthz', out: 'ok · 面板仍在响应，终端走 PTY 直连' },
];

/** 宿主机终端页：强调不依赖 sshd 的应急入口 */
export function DemoTerminal() {
  return (
    <div className="demo-view">
      <div className="demo-panel-head demo-panel-head--page">
        <div>
          <h3>宿主机终端</h3>
          <p>直接 fork PTY 跑本机 Shell，不依赖 sshd；一次性票据 + 独立 IP 白名单准入。</p>
        </div>
        <span className="demo-badge is-ok">
          <i className="pulse" /> PTY 直连
        </span>
      </div>

      <div className="demo-terminal glass">
        <div className="demo-terminal-bar">
          <span className="dots" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <span>root@node01 — bash · 不经过 sshd</span>
        </div>
        <div className="demo-terminal-body mono">
          {LINES.map((l) => (
            <div className="term-line" key={l.cmd}>
              <div>
                <span className="term-prompt">{l.prompt}</span> {l.cmd}
              </div>
              <div className={l.warn ? 'term-out is-warn' : 'term-out'}>{l.out}</div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
