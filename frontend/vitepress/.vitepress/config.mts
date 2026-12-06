import { defineConfig } from 'vitepress'

// 官网部署在站点根路径（腾讯云 EdgeOne Pages / Makers 均按根路径分发）
const base = '/'

export const VITEPRESS_BASE = base

export default defineConfig({
  title: 'GoPanel',
  description: '面向站长的全能 Web 服务管理面板（前后端分离 · 单二进制交付）',
  lang: 'zh-CN',
  base,
  // 文档里会引用仓库内暂未纳入站点的文件（如配置示例），先不因死链中断构建
  ignoreDeadLinks: true,
  head: [
    // 图标：SVG 优先（矢量、深浅色一致），雪碧图兜底；源文件见仓库 brand/
    ['link', { rel: 'icon', type: 'image/svg+xml', href: `${base}logo.svg` }],
    ['link', { rel: 'icon', type: 'image/png', sizes: '512x512', href: `${base}logo.png` }],
    ['link', { rel: 'apple-touch-icon', sizes: '180x180', href: `${base}logo.png` }],
    ['meta', { name: 'theme-color', content: '#1D5CE6' }],
    ['meta', { name: 'apple-mobile-web-app-capable', content: 'yes' }],
    ['meta', { name: 'apple-mobile-web-app-status-bar-style', content: 'black' }],
  ],

  themeConfig: {
    logo: { src: '/logo.png', alt: 'GoPanel' },

    nav: [
      { text: '首页', link: '/' },
      { text: 'Git / Docker 加速', link: '/guide/acceleration' },
      { text: '指南', link: '/guide/introduction' },
      { text: '安装部署', link: '/deploy/quickstart' },
      { text: '参考', link: '/reference/configuration' },
      {
        text: '更多',
        items: [
          { text: '更新日志', link: '/changelog' },
          { text: '常见问题', link: '/deploy/faq' },
          { text: '代码仓库', link: 'https://cnb.cool/liumou178/GoPanel' },
          { text: '问题反馈', link: 'https://cnb.cool/liumou178/GoPanel/-/issues' },
          { text: '作者博客', link: 'https://liumou.site/' },
        ],
      },
    ],

    sidebar: {
      '/guide/': [
        {
          text: '开始',
          items: [
            { text: '项目介绍', link: '/guide/introduction' },
            { text: '功能总览', link: '/guide/features' },
            { text: '快速上手', link: '/guide/quickstart' },
            { text: '界面预览', link: '/guide/preview' },
          ],
        },
        {
          text: '功能说明',
          items: [
            { text: '网站与反向代理', link: '/guide/website' },
            { text: 'SSL 证书', link: '/guide/certificate' },
            { text: '服务器运维', link: '/guide/server' },
            { text: 'SSH 与堡垒机', link: '/guide/ssh-bastion' },
            { text: '远程桌面', link: '/guide/desktop' },
            { text: '防火墙与端口转发', link: '/guide/firewall' },
            { text: '文件管理', link: '/guide/file' },
            { text: '计划任务', link: '/guide/cron' },
            { text: '数据库管理', link: '/guide/database' },
            { text: '容器管理', link: '/guide/container' },
            { text: '容器禁止主动出站', link: '/guide/container#禁止主动出站-快捷配置' },
            { text: 'Git 与 Docker 加速', link: '/guide/acceleration' },
            { text: '备份与迁移', link: '/guide/backup' },
            { text: 'DNS 与解析联动', link: '/guide/dns' },
            { text: '应用商店', link: '/guide/store' },
            { text: '系统设置与安全', link: '/guide/security' },
            { text: '账号与访问控制', link: '/guide/user' },
          ],
        },
        {
          text: '更多',
          items: [
            { text: '与原项目的差异', link: '/guide/difference' },
            { text: '常见问题', link: '/deploy/faq' },
          ],
        },
      ],
      '/deploy/': [
        {
          text: '安装与部署',
          items: [
            { text: '安装方式总览', link: '/deploy/quickstart' },
            { text: '环境要求', link: '/deploy/requirements' },
            { text: '一键脚本安装（二进制）', link: '/deploy/binary' },
            { text: '手动运行二进制', link: '/deploy/manual-binary' },
            { text: '从源码构建', link: '/deploy/build' },
            { text: 'go install 安装（源码）', link: '/deploy/go-install' },
          ],
        },
        {
          text: '初始化与运维',
          items: [
            { text: '安装向导与账号', link: '/deploy/setup' },
            { text: '常用地址与安全入口', link: '/deploy/access' },
            { text: 'HTTPS 与自建 CA 信任', link: '/deploy/ca-trust' },
            { text: '升级与备份', link: '/deploy/upgrade' },
            { text: '部署自检与排障', link: '/deploy/troubleshooting' },
            { text: '常见问题', link: '/deploy/faq' },
          ],
        },
      ],
      '/reference/': [
        {
          text: '参考手册',
          items: [
            { text: '命令行参数', link: '/reference/cli' },
            { text: '环境变量', link: '/reference/env' },
            { text: '配置文件', link: '/reference/configuration' },
            { text: '接口约定', link: '/reference/api' },
            { text: '技术栈', link: '/reference/tech-stack' },
            { text: '术语表', link: '/reference/glossary' },
            { text: '应用商店规范', link: '/reference/store-spec' },
          ],
        },
      ],
      '/api/': [
        {
          text: '开发者',
          items: [
            { text: '接口约定', link: '/reference/api' },
            { text: '应用商店规范', link: '/reference/store-spec' },
            { text: '环境变量统一规范', link: '/reference/store-env' },
            { text: '开发指引', link: '/developer' },
            { text: '参与贡献', link: '/contributing' },
          ],
        },
      ],
    },

    socialLinks: [
      { icon: 'github', link: 'https://cnb.cool/liumou178/GoPanel', ariaLabel: '代码仓库' },
    ],

    footer: {
      message: '基于 AGPL-3.0 协议发布',
      copyright: 'Copyright © 2025-present 坐公交也用券',
    },

    search: {
      provider: 'local',
    },

    editLink: {
      pattern: 'https://cnb.cool/liumou178/GoPanel/-/edit/master/frontend/vitepress/:path',
      text: '在 CNB 上编辑此页',
    },

    // ⚠️ 必须为 false：VitePress 的「最后更新于」由 `git log -1 --pretty=%ai <file>`
    //    取时间戳实现（vitepress/dist/node 里 getGitTimestamp → cross-spawn "git"）。
    //    官网构建跑在 `node:22-alpine` 容器里，该镜像**没有 git**，
    //    spawn 直接抛 ENOENT 并让整次 build 判红（构建 cnb-ee2-1k3jfl2ia-005 即此因）。
    //    即使补上 git 二进制，容器里挂载的 /site 只是子目录、没有 .git 仓库，
    //    时间戳也恒为 0（无意义）。故这里彻底关掉，改为不依赖 git 的构建。
    lastUpdated: false,

    docFooter: { prev: '上一页', next: '下一页' },
    outline: { label: '页面导航' },
    returnToTopLabel: '回到顶部',
    sidebarMenuLabel: '菜单',
    darkModeSwitchLabel: '主题',
    lightModeSwitchTitle: '切换到浅色模式',
    darkModeSwitchTitle: '切换到深色模式',
  },
})
