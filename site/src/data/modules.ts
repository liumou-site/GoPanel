export interface PanelModule {
  id: string;
  name: string;
  short: string;
  meta: string;
  color: string;
  desc: string;
  hint: string;
  points: string[];
}

/** 六大核心模块：能力口径来自 README / docs */
export const MODULES: PanelModule[] = [
  {
    id: 'web',
    name: 'Web 服务',
    short: 'WEB',
    meta: '多网关',
    color: 'var(--mod-web)',
    desc: 'Nginx、OpenResty、Caddy 同屏纳管，建站、反代、负载均衡与 HTTPS 一站配置。',
    hint: 'example.com → 127.0.0.1:8080',
    points: [
      '站点配置存库按需渲染，变更即时写盘并 reload',
      '配置语法检查失败自动回滚，不把服务写挂',
      '宿主机直装与容器内运行的网关都能适配',
    ],
  },
  {
    id: 'cert',
    name: '证书与 DNS',
    short: 'TLS',
    meta: '签发/续签',
    color: 'var(--mod-cert)',
    desc: '私有 CA、ACME 与云厂商接口多通道，证书签发与续签不再依赖单一链路。',
    hint: '*.example.com · 自动续签',
    points: [
      '阿里云 CAS / 腾讯云 SSL / 华为云 CCM 原生接口直签',
      '支持 ACME DNS-01 与面板私有 CA 通配符证书',
      'DNS 解析联动，证书到期自动续签与提醒',
    ],
  },
  {
    id: 'container',
    name: '多容器引擎',
    short: 'CT',
    meta: '5 引擎',
    color: 'var(--mod-container)',
    desc: 'Docker、Kiri、Podman、nerdctl、LXC 同屏纳管，一键切换默认引擎。',
    hint: 'docker ps · podman ps · lxc list',
    points: [
      '容器、Compose 编排、镜像、网络与卷按引擎聚合',
      '支持用户级 rootless Kiri / Podman 引擎',
      'Docker Buildx 构建器管理与 LXC 模板镜像',
    ],
  },
  {
    id: 'store',
    name: '应用商店',
    short: 'APP',
    meta: '开放规范',
    color: 'var(--mod-store)',
    desc: '仓库即商店：按 gopanel.store/v1 提供仓库或目录即可成为商店源。',
    hint: 'gopanel.store/v1 · gopanel.toml',
    points: [
      '仓库根目录 gopanel.toml 自注册，动态参数表单自动渲染',
      '版本跟上游 Git tag / 镜像 tag 走，无需等商店同步',
      '支持 docker / binary / package 三种部署形态',
    ],
  },
  {
    id: 'database',
    name: '数据库管理',
    short: 'DB',
    meta: '6 引擎',
    color: 'var(--mod-db)',
    desc: 'MySQL、MariaDB、PostgreSQL、Redis、Valkey、MongoDB 统一纳管。',
    hint: 'mysql · postgres · redis',
    points: [
      '实例纳管、备份恢复与定时备份任务',
      '内置网页终端，排障不必再装客户端',
      '连接信息与运行状态集中查看',
    ],
  },
  {
    id: 'ops',
    name: '服务器运维',
    short: 'OPS',
    meta: '终端 · 桌面 · 守护 · systemd',
    color: 'var(--mod-ops)',
    desc: '宿主机终端、远程桌面、SSH 与堡垒机、SSH 守护、systemd 服务与定时任务、防火墙、计划任务、文件管理与备份迁移。',
    hint: 'web terminal · remote desktop · ssh guardian · systemd',
    points: [
      '宿主机终端不依赖 sshd；远程桌面把宿主机图形桌面转发到浏览器',
      'SSH 守护巡检 sshd 服务、端口与配置完整性，异常自动重启并还原备份',
      'systemd 服务全量枚举与启停自启，.timer 定时任务调度与上下次触发可查',
      '一次性票据 + 独立 IP 白名单准入，堡垒机开关仅宿主机终端可改，任务中心与在线升级齐全',
    ],
  },
];
