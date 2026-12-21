import { DEV_INSTALL_CMD, SITE } from './site';

export interface DeployCommand {
  label: string;
  file: string;
  code: string;
}

export interface DeployTab {
  id: string;
  label: string;
  commands: DeployCommand[];
  notes: string[];
}

export const DEPLOY_TABS: DeployTab[] = [
  {
    id: 'script',
    label: '一键脚本',
    commands: [
      {
        label: '默认安装',
        file: 'terminal — bash',
        code: `curl -fsSL ${SITE.installUrl} | bash`,
      },
      {
        label: '指定端口',
        file: 'terminal — bash',
        code: `curl -fsSL ${SITE.installUrl} | bash -s -- -p 8080`,
      },
    ],
    notes: [
      '自动识别 amd64 / arm64，下载最新正式 Release 并校验 SHA256，生成默认 SQLite 配置、注册 systemd 服务并启动。',
      '新装默认 HTTPS，打开脚本打印的地址（本机为 https://localhost:12395/），首次进入安装向导设置管理员。',
    ],
  },
  {
    id: 'dev',
    label: '开发版',
    commands: [
      {
        label: '开发版安装',
        file: 'terminal — dev',
        code: DEV_INSTALL_CMD,
      },
    ],
    notes: [
      '跟随 master 最新构建，发布在 Release 的 dev 标签下，适合提前体验新功能与回归验证。',
      '安装流程与正式版一致，同样校验 SHA256 并注册 systemd 服务。',
    ],
  },
  {
    id: 'binary',
    label: '手动二进制',
    commands: [
      {
        label: '解压运行',
        file: 'terminal — manual',
        code: `tar -xzf GoPanel-linux-amd64.tar.gz
chmod +x GoPanel-linux-amd64
./GoPanel-linux-amd64`,
      },
      {
        label: '仅安装不启动',
        file: 'terminal — manual',
        code: `curl -fsSL ${SITE.installUrl} | bash -s -- --no-start`,
      },
    ],
    notes: [
      '前端产物已内嵌进单文件二进制，无需额外静态目录；默认配置在 /etc/gopanel/config.toml，数据在安装目录 data/ 下。',
      '支持 -p / -port（可空格传值）与 -c=路径 / -config=路径 等参数；-config 必须用等号，完整参数与排障命令见官网文档。',
    ],
  },
  {
    id: 'download',
    label: '直接下载',
    commands: [],
    notes: [],
  },
];

export const DEPLOY_FORMS = [
  { name: '一键脚本', meta: 'systemd · amd64 / arm64', detail: '自动校验 SHA256 并注册开机自启' },
  { name: '静态二进制', meta: '单文件 · 无外部依赖', detail: '前端 go:embed 内嵌，拷贝即运行' },
  { name: '默认 HTTPS', meta: '端口 12395 · 自建 CA', detail: '首次访问进入安装向导，无默认密码' },
  { name: 'SQLite 默认', meta: '零外部数据库', detail: '可切换 MySQL / MariaDB / PostgreSQL' },
];
