/** 官网文档目录：内容源为 site/docs/*.md，构建时由 Vite 内联为原始文本。 */
const sources = import.meta.glob('../../docs/**/*.md', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

function slugOf(file: string): string {
  return file.replace(/^.*\/docs\//, '').replace(/\.md$/, '');
}

export const DOCS: Record<string, string> = Object.fromEntries(
  Object.entries(sources).map(([file, content]) => [slugOf(file), content]),
);

export interface DocItem {
  slug: string;
  title: string;
}

export interface DocGroup {
  title: string;
  items: DocItem[];
}

export const DOC_GROUPS: DocGroup[] = [
  {
    title: '开始',
    items: [
      { slug: 'index', title: '文档首页' },
      { slug: 'guide/introduction', title: '项目介绍' },
      { slug: 'guide/features', title: '功能总览' },
      { slug: 'guide/quickstart', title: '快速上手' },
      { slug: 'guide/preview', title: '界面预览' },
      { slug: 'guide/comparison', title: '与 1Panel / 宝塔的差异' },
    ],
  },
  {
    title: '网站与服务',
    items: [
      { slug: 'guide/website', title: '网站与反向代理' },
      { slug: 'guide/certificate', title: 'SSL 证书' },
      { slug: 'guide/dns', title: 'DNS 与解析联动' },
      { slug: 'guide/database', title: '数据库管理' },
      { slug: 'guide/store', title: '应用商店' },
      { slug: 'guide/container', title: '容器管理' },
      { slug: 'guide/acceleration', title: 'Git / Docker 加速' },
    ],
  },
  {
    title: '主机与安全',
    items: [
      { slug: 'guide/server', title: '服务器运维' },
      { slug: 'guide/ssh-bastion', title: 'SSH 与堡垒机' },
      { slug: 'guide/desktop', title: '远程桌面' },
      { slug: 'guide/firewall', title: '防火墙与端口转发' },
      { slug: 'guide/file', title: '文件管理' },
      { slug: 'guide/cron', title: '计划任务' },
      { slug: 'guide/security', title: '安全设置' },
      { slug: 'guide/user', title: '账号与访问控制' },
      { slug: 'guide/backup', title: '备份与迁移' },
    ],
  },
  {
    title: '安装部署',
    items: [
      { slug: 'deploy/quickstart', title: '安装方式总览' },
      { slug: 'deploy/requirements', title: '环境要求' },
      { slug: 'deploy/binary', title: '一键脚本安装' },
      { slug: 'deploy/manual-binary', title: '手动运行二进制' },
      { slug: 'deploy/build', title: '从源码构建' },
      { slug: 'deploy/go-install', title: 'go install 安装' },
      { slug: 'deploy/setup', title: '安装向导与账号' },
      { slug: 'deploy/access', title: '常用地址与安全入口' },
      { slug: 'deploy/ca-trust', title: '自建 CA 信任' },
      { slug: 'deploy/upgrade', title: '升级与备份' },
      { slug: 'deploy/troubleshooting', title: '部署排障' },
      { slug: 'deploy/faq', title: '常见问题' },
    ],
  },
  {
    title: '参考手册',
    items: [
      { slug: 'reference/cli', title: '命令行参数' },
      { slug: 'reference/configuration', title: '配置文件' },
      { slug: 'reference/env', title: '环境变量' },
      { slug: 'reference/api', title: '接口约定' },
      { slug: 'reference/tech-stack', title: '技术栈' },
      { slug: 'reference/glossary', title: '术语表' },
      { slug: 'reference/store-spec', title: '应用商店规范' },
      { slug: 'reference/store-env', title: '环境变量规范' },
    ],
  },
  {
    title: '开发者',
    items: [
      { slug: 'developer', title: '开发指引' },
      { slug: 'contributing', title: '参与贡献' },
      { slug: 'changelog', title: '更新日志' },
      { slug: 'guide/difference', title: '与原项目的差异' },
    ],
  },
];

export const DOC_LIST: DocItem[] = DOC_GROUPS.flatMap((group) => group.items);

export const DOC_TITLES: Record<string, string> = Object.fromEntries(
  DOC_LIST.map((item) => [item.slug, item.title]),
);
