export interface FaqItem {
  q: string;
  a: string[];
}

export const FAQS: FaqItem[] = [
  {
    q: '默认端口是多少？第一次打开要做什么？',
    a: [
      '面板默认监听 12395 并开启 HTTPS，证书由面板自建 CA 签发，首次访问浏览器提示「不受信任」属预期，导入 CA 后即可消除。',
      '系统未初始化时根路径会直接进入安装向导，由你设置管理员账号与密码，不预置任何默认账号；数据库默认 SQLite，无需额外部署。',
    ],
  },
  {
    q: '数据存在哪里？可以换 MySQL / PostgreSQL 吗？',
    a: [
      '默认配置在 /etc/gopanel/config.toml，SQLite 数据库、证书与上传数据在安装目录（默认 /opt/gopanel）的 data/ 下。',
      '面板自身支持 MySQL / MariaDB / PostgreSQL 等外部数据库，在配置或安装时指定连接信息即可；统计端另有独立多数据库编排示例。',
    ],
  },
  {
    q: 'Docker 镜像和 GitHub Release 拉不动怎么办？',
    a: [
      '容器管理 → 镜像加速内置多镜像站并发竞速，面板加速只影响面板拉取、立即生效；系统加速写入 daemon.json，失败自动回滚。',
      '应用商店 → GitHub 加速会对 Release 节点并发测速、按排名尝试并回退直连；面板自身安装与升级默认走 cnb.cool，不依赖 GitHub 直连。',
    ],
  },
  {
    q: '支持哪些容器引擎与 Web 网关？',
    a: [
      '容器引擎支持 Docker、Kiri、Podman、nerdctl、LXC，可在「容器管理 → 引擎」一键切换；支持用户级 rootless Kiri / Podman，保存前会探测连通性。',
      'Web 网关支持 Nginx、OpenResty、Caddy，站点按部署服务选择；配置写入前做语法检查，失败自动回滚，不会把线上服务写挂。',
    ],
  },
  {
    q: '应用商店怎么用？上架需要审核吗？',
    a: [
      '商店规范 gopanel.store/v1 完全公开：任何仓库、目录或 http(s) 地址都能作为商店源，可同时挂多个源；应用在仓库里放一份 gopanel.toml 自描述即可，无需经过人工审核。',
      '安装向导的版本列表直接从上游镜像 tag 或项目 Git tag 获取，支持 docker / binary / package 三种形态，上游发版即可安装。',
    ],
  },
  {
    q: '忘记管理员密码怎么办？项目开源吗？',
    a: [
      '在服务器上执行 ./GoPanel -rp 会随机重置后台密码并打印，也可用 ./GoPanel -rp=新密码 指定；登录后请及时修改。',
      'GoPanel 以 AGPL-3.0 协议开源，代码与 Release 在 CNB：cnb.cool/liumou178/GoPanel；使用文档就在本站「文档」入口。',
    ],
  },
];
