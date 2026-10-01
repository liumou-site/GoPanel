# gvt init — 项目初始化

从模板初始化新的全栈项目，交互式引导完成 10 步配置。

## 用法

```bash
gvt init                          # 交互模式（推荐）
gvt init --sub backend            # 在已有项目中新增后端子项目
gvt init --sub frontend           # 在已有项目中新增前端子项目
```

## 交互步骤

| 步骤 | 配置项 | 说明 |
|------|--------|------|
| 1/10 | Project Name | 项目名称（如 my-project） |
| 2/10 | Go Module Path | Go 模块路径（如 github.com/user/my-project） |
| 3/10 | Description | 项目描述 |
| 4/10 | Author | 作者名 |
| 5/10 | Frontend Tech Stack | 前端技术栈：Vue 3 Portal / Vue 3 Admin / React |
| 6/10 | Allow Inline Styles | 是否允许 Vue 内联样式（默认 No） |
| 7/10 | Package Manager | 包管理器：pnpm（推荐）/ npm / yarn |
| 8/10 | ORM Framework | ORM 框架：GORM + MySQL / GORM + PostgreSQL / 无 |
| 9/10 | Use Docker | 是否生成 Docker 相关文件 |
| 10/10 | Init Git Repository | 是否初始化 Git 仓库 |

## 生成的文件结构

```
GoPanel/
├── backend/
│   ├── cmd/server/main.go
│   ├── config/
│   ├── database/
│   ├── handler/
│   ├── middleware/
│   ├── model/
│   │   └── (auth/, user/)        # 按 resource 分组
│   ├── pkg/
│   │   ├── logger/
│   │   └── response/
│   ├── repository/
│   ├── router/
│   ├── service/
│   └── setup/
├── frontend/
│   ├── portal/                   # Vue 3 前端（若选择）
│   └── admin/                    # Vue 3 管理后台（若选择）
├── .gvt/
│   └── hook/                     # 钩子检查配置
├── .githooks/
│   └── pre-commit                # Git 钩子
├── docker/                       # Docker 文件（若启用）
│   ├── backend/Dockerfile
│   ├── frontend/*/Dockerfile
│   ├── docker-compose.yml
│   └── scripts/
├── Makefile                      # 常用命令快捷方式
├── .gitignore
├── .dockerignore
├── buildkitd.toml                # buildx 镜像加速配置
├── go.mod                        # Go 模块定义
└── README.md                     # 项目说明
```

## 子项目模式

在已有项目中追加子模块：

```bash
gvt init --sub backend            # 新增后端模块（复用现有前端）
gvt init --sub frontend           # 新增前端模块（复用现有后端）
```

> 子项目模式会检测已有配置，仅生成缺失的模块文件。

## 模板约定

- `.go` 模板文件以 `//go:build exclude` 开头，脚手架写入时自动去除
- 模板使用 ` / ` 分隔符（非标准 `{{ }}`）
- 前端脚手架运行时调用 `npx create-vite@latest`（需要 Node.js）

## 后续操作

```bash
cd GoPanel
go run ./backend/cmd/server       # 启动后端
cd frontend/portal && npm install && npm run dev   # 启动前端
gvt add --dir frontend/*          # 注册前端模块到钩子系统
gvt skill                         # 生成 AI Skill 文件
```
