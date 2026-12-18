export interface ComparisonRow {
  dimension: string;
  gopanel: string;
  onePanel: string;
  baota: string;
  /** GoPanel 单元格强调：优势或能力边界 */
  tone?: 'plus' | 'limit';
}

export const COMPARISON_ROWS: ComparisonRow[] = [
  {
    dimension: '授权与费用',
    gopanel: '完全免费：AGPL-3.0 开源，无收费授权、无功能授权限制',
    onePanel: '社区版开源免费，另提供企业版本',
    baota: '免费版与商业版并行，部分增值功能需付费',
    tone: 'plus',
  },
  {
    dimension: '面板交付',
    gopanel: '单一二进制，前端 go:embed 内嵌',
    onePanel: '容器化安装为主',
    baota: '脚本安装的系统服务',
    tone: 'plus',
  },
  {
    dimension: '面板自身部署',
    gopanel: '仅二进制宿主机安装，不支持面板容器化',
    onePanel: '以 Docker 容器方式部署',
    baota: '宿主机脚本安装',
    tone: 'limit',
  },
  {
    dimension: 'Web 网关',
    gopanel: 'Nginx / OpenResty / Caddy 并存，语法失败自动回滚',
    onePanel: '以 Nginx / OpenResty 为主',
    baota: '以 Nginx / Apache 为主',
    tone: 'plus',
  },
  {
    dimension: '容器引擎',
    gopanel: 'Docker / Kiri / Podman / nerdctl / LXC 五引擎',
    onePanel: '以 Docker / Compose 为主',
    baota: '以 Docker 为主',
    tone: 'plus',
  },
  {
    dimension: '应用商店',
    gopanel: 'gopanel.store/v1 开放规范，仓库 gopanel.toml 自注册，免审核；以注册信息为主',
    onePanel: '应用商店以容器应用为主，应用条目由官方维护',
    baota: '软件商店以一键安装包为主',
  },
  {
    dimension: '应用版本更新',
    gopanel: '不绑定商店版本：直接读上游镜像 / Git tag，上游发版即可安装；可开启自动更新，无需商店主动更新',
    onePanel: '应用版本由官方商店维护，需等待商店更新条目',
    baota: '软件版本随商店条目更新',
    tone: 'plus',
  },
  {
    dimension: '源码部署服务',
    gopanel: '不支持：业务服务需以 docker / binary / package 交付',
    onePanel: '以容器 / 镜像部署为主',
    baota: '支持源码上传与运行环境编译建站',
    tone: 'limit',
  },
  {
    dimension: '账号模型',
    gopanel: '单管理员信任域，不开放注册',
    onePanel: '多用户与权限体系',
    baota: '多用户与权限体系',
    tone: 'limit',
  },
];
