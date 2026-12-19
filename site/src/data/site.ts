/** 站点外部链接与安装命令：集中维护，改版只改这里 */
export const SITE = {
  name: 'GoPanel',
  tagline: '一个面板，管好整台服务器',
  license: 'AGPL-3.0',
  repo: 'https://cnb.cool/liumou178/GoPanel',
  github: 'https://github.com/liumou-site/GoPanel',
  releases: 'https://cnb.cool/liumou178/GoPanel/-/releases',
  readme: 'https://cnb.cool/liumou178/GoPanel/-/blob/master/README.md',
  docs: '#/docs/index',
  quickstart: '#/docs/deploy/quickstart',
  store: '#/docs/guide/store',
  panelStore: 'https://cnb.cool/liumou_site/Panel/PanelStore',
  issues: 'https://cnb.cool/liumou178/GoPanel/-/issues',
  installUrl: 'https://cnb.cool/liumou178/GoPanel/-/git/raw/master/scripts/install.sh',
  stats: 'https://statistics.gopanel.liumou.site/',
} as const;

export const INSTALL_CMD = `curl -fsSL ${SITE.installUrl} | bash`;
export const DEV_INSTALL_CMD = `curl -fsSL ${SITE.installUrl} | bash -s -- -v dev`;
