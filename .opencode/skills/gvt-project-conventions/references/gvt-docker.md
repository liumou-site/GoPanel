# gvt docker — Docker 镜像构建

基于 `.gvt/docker/` 配置执行宿主机预编译和多架构 Docker 镜像构建。配置采用「全局 + 每镜像」多文件结构，与钩子系统风格一致。

## 构建流程总览

```
gvt docker 执行时的完整流程：

1. 读取 .gvt/docker/config.toml（全局配置）+ images/*.toml（各镜像配置）
2. 执行镜像绑定的钩子模块（hook 字段）→ 代码检查 + 前端构建
3. 宿主机交叉编译 Go 二进制（prebuilt 模式）
   - 为每个目标平台生成对应的二进制文件
   - 文件命名：<output>-linux-<arch-suffix>
4. docker buildx 多平台构建
   - 将预编译产物 COPY 到运行镜像
   - 支持多架构并行构建
5. 推送镜像到配置的仓库
```

## 主命令

```bash
gvt docker                          # 根据配置构建/推送全部镜像
gvt docker --tag v1.0               # 指定镜像标签
gvt docker -i portal -i admin       # 仅构建指定镜像（可重复）
gvt docker --no-hook                # 跳过镜像绑定的钩子流程
gvt docker --local                  # 本地构建（auto 平台，不使用 buildx，不推送，默认标签 local）
gvt docker --mode dev               # 按环境构建（标签 dev；test→test；prod→default_tag）
```

### 参数

| 参数 | 简写 | 说明 |
|------|------|------|
| `--tag` | `-t` | 镜像标签（优先级高于 `--mode` 与 `default_tag`） |
| `--image` | `-i` | 仅构建指定镜像（可重复；默认全部） |
| `--no-hook` | | 跳过绑定的钩子流程 |
| `--local` | | 本地构建：忽略配置平台，使用 `auto` 且不使用 buildx，不推送，默认标签 `local` |
| `--mode` | | 环境模式：`dev`（标签 dev）/ `test`（标签 test）/ `prod`（使用 `default_tag`） |

## 子命令

### gvt docker cross — 交叉编译

仅执行宿主机交叉编译，不构建 Docker 镜像。**用于构建前验证交叉编译是否通过**：

```bash
gvt docker cross                              # 交叉编译所有镜像
gvt docker cross --arch amd64                 # 指定架构
gvt docker cross --arch arm64                 # 仅 arm64
gvt docker cross -i backend                   # 仅编译指定镜像
gvt docker cross -i backend --arch arm64      # 指定镜像和架构
```

| 参数 | 说明 |
|------|------|
| `--arch` | 目标架构：`amd64` / `arm64` / `all`（默认 `all`） |
| `-i` | 仅编译指定镜像（可重复） |
| `--no-hook` | 跳过绑定的钩子流程 |

> `--arch` 也支持平台格式如 `linux/arm/v7`，gvt 会自动解析为 `GOARCH=arm GOARM=7`。

### gvt docker add — 添加 Dockerfile 到配置

将 Dockerfile 注册到 `.gvt/docker/` 构建配置（全局 `config.toml` + 独立镜像文件 `images/<name>.toml`）。配置唯一值基于 Dockerfile 路径：若已存在则更新，否则新增。镜像名称必须用 `-n` 手动指定（必填）；远程镜像名从仓库列表首个地址 + 名称自动生成。

```bash
gvt docker add -f Dockerfile                        # 根目录 Dockerfile
gvt docker add -f docker/backend/Dockerfile          # 指定路径
gvt docker add -f Dockerfile.backend -n myapp        # 指定名称
gvt docker add -f Dockerfile.backend -r registry.example.com -n myapp  # 指定仓库
gvt docker add -f Dockerfile.backend --type prebuilt --src-dir backend/cmd/redirect --output redirect
gvt docker add --dir backend -n myapp                # 自动探测模块目录
```

#### 高级选项

| 参数 | 说明 |
|------|------|
| `-f` / `--dockerfile` | Dockerfile 路径（相对项目根，必填） |
| `-n` / `--name` | 镜像名称（必填，覆盖自动推导） |
| `-r` / `--registry` | 镜像仓库地址（可多次指定；构建时对所有仓库推送） |
| `--type` | 构建类型：`full`（自包含）/ `prebuilt`（宿主机预编译） |
| `--src-dir` | Go 源码目录（可多次指定） |
| `--output` | 交叉编译输出名（与 `--src-dir` 一一对应） |
| `--arch` | 构建架构（默认 `amd64` + `arm64`） |
| `--dir` | 模块目录（自动探测 Dockerfile） |
| `--biz-type` | 业务类型：`separated`（前后端分离）/ `embedded`（后端内嵌前端） |
| `--frontend` | 绑定前端目录（embedded 时自动复制 dist） |
| `--embed-dir` | 后端嵌入目录（embedded 时默认 `backend/web`） |
| `--hook` | 绑定 `.gvt/hook/` 钩子模块名称（可多次指定；构建前按顺序执行对应模块的完整流程）。名称取值见 `gvt hook ls` 输出的模块名（如 `portal`、`backend`、`frontend-portal`） |
| `--build-arg` | 构建参数（可多次指定，`KEY=VALUE`，通过 `docker build --build-arg` 传入） |

### gvt docker clean — 清理缓存

清理 buildx 构建缓存：

```bash
gvt docker clean                    # 清理当前构建器的悬挂缓存
gvt docker clean --all              # 清理所有未使用的缓存
gvt docker clean --builder <name>   # 清理指定构建器的缓存
```

| 参数 | 说明 |
|------|------|
| `--all` | 清理所有未使用的构建缓存 |
| `--builder` | 指定构建器名称（默认配置中的 `builder_name`） |

### gvt docker ls — 列出镜像

列出 `.gvt/docker/images/` 中已注册的全部镜像。

## 配置文件

### 全局配置 — `.gvt/docker/config.toml`

```toml
[build]
# 镜像仓库地址列表（留空 [] 则仅本地构建，不推送）
registries = []

# 默认镜像标签（--tag 未指定时使用）
default_tag = "latest"

# 是否推送镜像到仓库
push = false

# 是否使用 Docker 构建缓存
cache = false

# buildx 构建器名称（用于多架构构建）
builder_name = "gvt-builder"

# 目标平台列表（可选值见下表）
platforms = ["linux/amd64", "linux/arm64"]

# 是否自动添加版本标签（当镜像绑定了版本集合时生效）
auto_version_tag = true
```

#### 支持的目标平台

| 平台字符串 | CPU 架构 | Go 交叉编译参数 | 适用场景 |
|-----------|---------|----------------|---------|
| `linux/amd64` | x86_64 | `GOARCH=amd64` | 最常见的服务器架构 |
| `linux/arm64` | ARM 64 位 | `GOARCH=arm64` | Apple Silicon、树莓派 4/5 |
| `linux/arm/v7` | ARM 32 位 | `GOARCH=arm GOARM=7` | 树莓派 2/3 |
| `linux/386` | x86 32 位 | `GOARCH=386` | 旧式 32 位系统 |
| `auto` | 自动检测 | 宿主机原生架构 | 本地调试（不使用 buildx） |

**平台规则**：
- 仅含 `auto` → 原生 docker build，单架构，不推送
- 单个平台（不含 auto） → buildx 构建，可用 `--load` 加载到本地
- 多个平台（不含 auto） → buildx 构建，**强制推送到仓库**

### 镜像配置 — `.gvt/docker/images/<name>.toml`

```toml
# .gvt/docker/images/backend.toml
[image]
name = "backend"
# 远程仓库地址列表（完整路径，不含标签）；构建时为每个地址生成 -t 标签并推送
remote = ["registry.example.com/myproject-backend"]
dockerfile = "docker/backend/Dockerfile"
context = "."
description = "后端服务"

# 构建类型：full 自包含 / prebuilt 宿主机预编译
build_type = "prebuilt"
# 预编译源码目录（build_type = prebuilt 时使用）
src_dirs = [
    { path = "backend/cmd/server", output = "server" },
]

# 绑定的 .gvt/hook/ 钩子模块名称列表（取值见 `gvt hook ls`）；
# 非空时宿主机构建前按顺序执行对应模块的完整流程
hook = ["portal", "backend"]

# 构建参数（通过 docker build --build-arg 传入）
build_args = { GOPROXY = "https://goproxy.cn,direct" }

# 业务类型：separated 前后端分离 / embedded 后端内嵌前端
biz_type = "embedded"
# embedded 专用：前端 dist 复制目标与输出目录
backend_embed_dir = "backend/web"
frontend_output_dir = "frontend/portal/dist"
copy_resources = true
```

#### 字段说明

| 字段 | 说明 |
|------|------|
| `name` | 镜像名称（唯一标识，用于文件命名、远程标签和显示） |
| `remote` | 远程仓库地址列表（完整路径，不含标签）；构建时为每个地址生成标签并推送 |
| `dockerfile` | Dockerfile 路径（相对项目根目录） |
| `context` | 构建上下文目录（相对项目根目录） |
| `description` | 镜像描述（仅展示，不影响构建） |
| `port` | 服务端口（可选） |
| `build_type` | `full` 自包含 / `prebuilt` 宿主机预编译 |
| `src_dirs` | 预编译源码目录列表（含 `path`/`output`/`out_dir`/`arch_file`/`extra_args`），`prebuilt` 时使用 |
| `hook` | 绑定的钩子模块名称列表（取值见 `gvt hook ls`）；按列表顺序在构建前执行各模块完整流程 |
| `build_args` | 构建参数 map，通过 `docker build --build-arg` 传入 |
| `biz_type` | `separated` 前后端分离 / `embedded` 后端内嵌前端 |
| `backend_embed_dir` | embedded 专用：后端嵌入目录 |
| `frontend_output_dir` | embedded 专用：前端构建输出目录 |
| `copy_resources` | embedded 专用：是否自动复制前端资源到后端嵌入目录 |

## 多架构构建详解

### prebuilt 模式

`prebuilt` 构建类型在宿主机上交叉编译 Go 二进制，然后通过 Dockerfile 直接 COPY 产物到运行镜像。

**交叉编译流程**：
1. gvt 从 `platforms` 配置解析每个平台
2. 为每个平台设置正确的 Go 编译环境变量（`GOARCH`、`GOARM` 等）
3. 输出文件命名：`<output>-linux-<suffix>`（suffix 取值见下表）

| 平台 | Go 环境变量 | 输出文件名后缀 | 示例文件名 |
|------|-----------|--------------|-----------|
| `linux/amd64` | `GOARCH=amd64` | `amd64` | `server-linux-amd64` |
| `linux/arm64` | `GOARCH=arm64` | `arm64` | `server-linux-arm64` |
| `linux/arm/v7` | `GOARCH=arm GOARM=7` | `arm-v7` | `server-linux-arm-v7` |
| `linux/386` | `GOARCH=386` | `386` | `server-linux-386` |

**Dockerfile 适配**：

Docker buildx 在多平台构建时会自动设置 `TARGETARCH` 和 `TARGETVARIANT` 内置变量。prebuilt 模式的 Dockerfile 需要用这两个变量来匹配预编译文件名：

```dockerfile
FROM alpine:3.21

ARG TARGETARCH
ARG TARGETVARIANT

WORKDIR /app
# ${TARGETVARIANT:+-}${TARGETVARIANT} 在无 variant 时展开为空，有 variant（如 arm/v7）时展开为 -v7
COPY prebuilt/server-linux-${TARGETARCH}${TARGETVARIANT:+-}${TARGETVARIANT} /app/server

CMD ["/app/server"]
```

**变量展开示例**：

| 平台 | TARGETARCH | TARGETVARIANT | 文件名表达式展开结果 |
|------|-----------|--------------|-------------------|
| `linux/amd64` | `amd64` | _(空)_ | `server-linux-amd64` |
| `linux/arm64` | `arm64` | _(空)_ | `server-linux-arm64` |
| `linux/arm/v7` | `arm` | `v7` | `server-linux-arm-v7` |

> `${TARGETVARIANT:+-}` 是 Docker buildx 的参数扩展语法：当 `TARGETVARIANT` 非空时展开为 `-`，否则展开为空。

### full 模式

`full` 构建类型在 Dockerfile 内完成全部编译（多阶段构建），无需宿主机预编译。Dockerfile 中直接使用 `FROM golang:xxx` 编译 Go 代码。

> full 模式不需要适配 `TARGETVARIANT`，因为编译在 Docker 容器内完成。

## 构建技巧

**`gvt docker` 一键完成全部流程**：绑定钩子检查 → 交叉编译 → 多架构构建 → 推送。正常发版时直接执行 `gvt docker` 即可，无需手动先跑 `gvt hook`。

**调试时按以下步骤逐步缩小问题范围**：

1. **用 `cross` 仅预编译**：`gvt docker cross -i backend`（仅交叉编译，不构建镜像，验证编译通过）
2. **用 `-i` 单镜像构建**：`gvt docker -i backend`（仅构建指定镜像，仍含绑定钩子）
3. **用 `--no-hook` 跳过钩子**：`gvt docker -i backend --no-hook`（跳过绑定的钩子检查，仅交叉编译 + 构建）
4. **用 `--local` 本地构建**：`gvt docker -i backend --local`（不推送，单架构，用于本地验证）
5. **验证通过后全量构建**：`gvt docker`

> 镜像加速通过项目根目录 `buildkitd.toml` 配置。
