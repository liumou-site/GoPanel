# GoPanel 项目长期约定

## 凭据与密钥（internal/secret）

- 所有凭据加解密一律走 `internal/secret`，禁止在业务包里自建加密实现：
  `secret.Encrypt(plain, context)` / `secret.Decrypt(stored, context)` / 安全码摘要 `secret.HashSecurityCode`（返回 error）/ `secret.VerifySecurityCode`。
- **新增凭据用途前必须先登记新 context**（`internal/secret/codec.go` 的 `Context*` 常量），禁止复用既有 context —— 域分离是硬边界，跨用途解密必须失败。
- 主密钥优先级：env `GOPANEL_BASTION_KEY` → 密钥文件 `data/master.key`（0600，首启自动生成并复用）。
  两者都不可用即视为密钥不可用，加解密与摘要**直接报错**；不得再引入任何可预测兜底密钥（主机名/默认串一律禁止）。
- **开发阶段不保留任何向后兼容**：密文只接受 `enc:v2:<keyid>:<b64>`，非该格式（明文、旧版本密文等）一律返回 `secret.ErrDecrypt`。
  禁止为兼容旧数据回退 codec（这条在项目进入正式版前持续有效；进入正式版后如需变更需重新评审）。

## 开发阶段口径

- 项目仍处开发阶段：**不保留向后兼容**。数据结构、密文格式、接口契约需要变更时直接改，不留旧版本分支、不做数据迁移兜底、不写 legacy 兼容代码；废弃实现整体删除，不保留死代码。
- 遗留数据的处理方式是「报错 + 重新保存」，而不是「兼容读取」。

## 分层规范

- 依赖方向：handler → service → repository → store/model，**service 层禁止直接 `store.GetDB()`**（经 `internal/repository/*`）。
- 单文件 ≤250 行，超了就按同类语义拆分小文件（如 bastion 的 `session_*.go` 系列）。

## 工程门禁（提交前跑）

```bash
go build ./...
go vet ./internal/... ./cmd/gopanel/ ./frontend/embed/ ./tool/checkline/ ./tool/depsactive/
go run ./tool/checkline internal cmd frontend/embed
```

## Docker 版本兼容口径（2026-11-26 定）

- Docker 客户端必须开 API 版本协商（`client.WithAPIVersionNegotiation()`，`internal/service/docker/client.go`），否则低版本 daemon 报「client version too new」伪装成连接失败。
- 最低接管版本 **18.09**（`MinSupportedMajor/Minor`，docker_version.go）：原 26 门槛是容器运行方案遗留，面板改二进制宿主机运行后由 optionVersions 逐项矩阵承担版本边界。
- 体检（systemcheck）口径：**<26 报 warning「版本过低」并建议升级到 26+**（官方 docker-ce 仓库），<18.09 点名低于面板最低支持版本；daemon 未跑/版本解析失败不产出条目。

## 本机环境注意

- Git Bash 的 PATH 被裁剪：bash 命令前加 `export PATH="/usr/bin:/bin:/c/Windows/System32:$PATH";`。
- 本机 `go test` 可能被沙箱拦 `fork/exec ... Access is denied`：先 `go test -c -o <dir>/x.test.exe <pkg>`，再直接执行该二进制。
- 测试二进制会在 cwd 生成 `data/master.key`、`data/logs/`；包级测试应通过 `TestMain` 设置 `secret.EnvKey` 避免写工作区，`.gitignore` 已忽略这两类产物。
- **本机 git 引用写入异常（2026-09-22 发现，已定位）**：对 `.git/refs/remotes/**` 与 `.git/packed-refs` 的写入会被静默丢弃——`git fetch` / `git update-ref` / `git push` 返回成功（`GIT_TRACE` 亦显示事务 `finish: 0`）但引用不落盘，导致 `git branch -vv` 恒显示 `ahead N`（远端其实已同步）。
  - **不是仓库损坏**：全新 clone 的仓库同样复现；**也不是本工具沙箱**（PowerShell 通道与非沙箱通道均复现）。疑似安全软件/minifilter 拦截 git 进程写 ref。
  - 提交、推送、`.git/objects` 与 `refs/heads/*`、`.git/logs` 均正常 → **判断推送是否成功一律以 `git ls-remote origin refs/heads/master` 为准**，不要相信本地 `origin/master` 跟踪引用。
  - 此前「工作区文件批量消失」疑似同源问题。
  - **修复显示用 workaround**（已验证）：`mkdir -p .git/refs/remotes/origin && printf '%s\n' <sha> > .git/refs/remotes/origin/master`。松散 ref 优先于 `packed-refs`；但该值是钉住的，远端更新后需重写。
