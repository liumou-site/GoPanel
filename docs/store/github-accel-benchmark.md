# GitHub 二进制加速下载本地实测

日期：2026-11-26。环境：Debian 12 (bookworm) x86_64，CNB 开发机，出网走普通公网路由。
目的：为应用商店 `type=binary` 的 GitHub 源确定内置镜像清单、动态节点 API 与回退策略。

## 实测样本

- 资产：`https://github.com/BurntSushi/ripgrep/releases/download/14.1.0/ripgrep-14.1.0-x86_64-unknown-linux-musl.tar.gz`
- 文件大小：2,527,296 字节；直连 SHA256：`f84757b07f425fe5cf11d87df6644691c644a5cd2348a2c670894272999d3ba7`
- GitHub API：`GET https://api.github.com/repos/BurntSushi/ripgrep/releases/tags/14.1.0`，`assets[]` 能解析出浏览器直链与大小；该资产 `digest` 为空，校验需以直连下载结果或已知发布摘要为准。
- 校验方式：完整下载 → `sha256sum` 对比直连 → `tar -tzf` 解压列表校验。

## 完整下载结果

| 节点 | 前缀 | 结果 | 耗时 | 字节 | SHA256 一致 |
| --- | --- | --- | ---: | ---: | --- |
| 直连 | — | 200 | 33.8s | 2,527,296 | 基准 |
| ghfast.top | `https://ghfast.top/` | 200 | 5.35s | 2,527,296 | 是 |
| ghp.fit2.fun | `https://ghp.fit2.fun/` | 200 | 3.92s | 2,527,296 | 是 |
| gh-proxy.com | `https://gh-proxy.com/` | 200 | 24.7s | 2,527,296 | 是 |
| gh.monlor.com | `https://gh.monlor.com/` | 200 | 10.1s | 2,527,296 | 是 |
| ghproxy.net | `https://ghproxy.net/` | 超时（收到 1,513,017/2,527,296） | >60s | 部分 | 否 |
| fastgit.cc | `https://fastgit.cc/` | 超时（收到 10,934/2,527,296） | >45s | 部分 | 否 |
| hub.gitmirror.com | `https://hub.gitmirror.com/` | DNS 解析失败 | 0.3s | 0 | — |
| github.moeyy.xyz | `https://github.moeyy.xyz/` | 连接 443 超时 | 10s | 0 | — |

所有成功节点均通过 `tar -tzf` 校验；两个超时节点留下的是不完整 `.part` 文件，必须在失败路径清理。

## 动态节点 API

- 来源：`https://proxy-pool.fit2.fun/github`，返回纯文本 URL 列表（每行一个前缀）；`https://proxy-pool.fit2.fun/list` 返回带 `[github]` 分段的多平台列表。
- 实测 `/github` 返回 `https://fastgit.cc`，但该节点实测下载超时；`/list` 还返回 `https://ghp.fit2.fun`、`https://gh.monlor.com`、`https://ghproxy.imciel.com` 等，其中前两个完整下载成功。
- 结论：动态列表只作为候选补充，接入前必须经 HEAD/Range 探测与真实下载回退验证；API 不可用或返回空列表时回退内置清单，不阻断安装。

## 结论

1. 内置默认前缀保留实测成功的四个：`https://ghfast.top/`、`https://ghp.fit2.fun/`、`https://gh.monlor.com/`、`https://gh-proxy.com/`。`ghproxy.net` / `fastgit.cc` 本机不稳定，不进默认清单。
2. 下载前先按内置 + 动态候选做短探测（HEAD/Range，总超时约 8s）并按延迟排序；实际下载按排名顺序尝试，最多 3 个镜像后直连兜底。
3. GitHub API 解析资产直链正常，但 `digest` 可能为空；不能把"API 解析成功"等同于"内容可信"，仍要用直连基准摘要或发布方摘要校验。
4. 直连在本机可用但明显慢于最优镜像；加速开关默认开启，用户可一键关闭回退原有 curl/wget 直连行为。
