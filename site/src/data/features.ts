export type FeatureIcon = 'layers' | 'shield' | 'folder' | 'key' | 'edit' | 'chart' | 'spark' | 'box';
export type FeatureVisual = 'store' | 'network' | 'engines' | 'deploy';

export interface Feature {
  icon: FeatureIcon;
  title: string;
  desc: string;
  wide?: boolean;
  tag?: string;
  visual?: FeatureVisual;
}

export const FEATURES: Feature[] = [
  {
    icon: 'box',
    title: '仓库即商店，应用自注册',
    desc: 'GoPanel 的商店不是内置一批固定应用，而是一套开放规范 gopanel.store/v1：任何仓库或目录填上地址就能成为商店源，应用在仓库根目录用 gopanel.toml 自注册，动态参数表单自动渲染。',
    wide: true,
    tag: '开放生态',
    visual: 'store',
  },
  {
    icon: 'spark',
    title: '大陆网络专项优化',
    desc: 'Docker 镜像源失效、GitHub Release 拉不动、公网 CA 申请超时——三条链路都做进产品：镜像多站并发竞速、Release 测速择优与直连兜底、云厂商证书接口直签。',
    wide: true,
    tag: '国内可用',
    visual: 'network',
  },
  {
    icon: 'layers',
    title: '多容器引擎',
    desc: 'Docker、Kiri、Podman、nerdctl、LXC 同屏纳管，切换默认引擎前先做连通性探测，容器、镜像与编排项目按引擎区分。',
    visual: 'engines',
  },
  {
    icon: 'shield',
    title: '多网关与证书',
    desc: 'Nginx、OpenResty、Caddy 并存，配置即时写盘、语法失败自动回滚；私有 CA、ACME 与云厂商接口多通道签发证书。',
  },
  {
    icon: 'folder',
    title: '数据库与文件',
    desc: 'MySQL、MariaDB、PostgreSQL、Redis、Valkey、MongoDB 纳管与备份恢复；文件管理、计划任务、防火墙与服务管理都在面板内。',
  },
  {
    icon: 'key',
    title: '宿主机终端不依赖 sshd',
    desc: '面板直接 fork PTY 跑本机 Shell，sshd 被误配挂掉照样能进；WebSocket + 一次性票据鉴权，独立 IP 白名单与堡垒机管理。',
  },
  {
    icon: 'chart',
    title: '任务中心与在线升级',
    desc: '安装、备份、构建等长任务后台执行、实时进度、可强制终止；API Key、站内通知、全量备份迁移与面板在线升级。',
  },
  {
    icon: 'box',
    title: '现代架构，单文件交付',
    desc: 'React 19 + antd 6 单页应用，Go gin + GORM 后端；前端产物 go:embed 嵌入二进制，默认 SQLite 零外部依赖，部署只需一个可执行文件。',
    wide: true,
    tag: '现代架构',
    visual: 'deploy',
  },
];
