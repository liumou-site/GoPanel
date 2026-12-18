# 应用商店规范

应用商店的仓库与应用通过 **TOML 描述文件**约定，仓库内示例：
[官方 PanelStore](https://cnb.cool/liumou_site/Panel/PanelStore)（`gopanel.toml` 为仓库根自注册文件，`app.toml` 为应用描述 / 离线导出文件）。

> 完整规范见仓库文档
> [`docs/store/spec.md`](https://cnb.cool/liumou178/GoPanel/-/blob/master/docs/store/spec.md)。

## 核心约定

1. **应用不允许携带脚本**：`install` / `uninstall` / `upgrade` 段已废弃并彻底移除，`app.toml` 中残留的脚本配置不会被面板解析执行
2. **安装由面板原生执行**：编排文件与 `.env` 落盘后，面板执行 `docker compose up -d`
3. **卸载由面板原生执行**：面板执行 `docker compose -f compose.yaml down`
   - 数据卷**默认保留**，勾选「删除数据卷」时追加 `-v`
   - 绑定挂载的宿主机目录不受影响
   - 缺少 `compose.yaml` 时返回明确提示
4. **环境变量统一**：编排项目根目录的 `.env` 为唯一明文来源，保存时同步刷新 `.env.example`
5. **端口必须声明作用**：每个 `[[ports]]` 都要写 `description`，安装向导会在对应端口行展示该说明

## 端口声明

`[[ports]]` 除宿主机端口、容器端口和访问类型外，还必须声明 `description`：

```toml
[[ports]]
host        = "${HOST_PORT}"   # 宿主机端口，建议写 compose 对应的 ${VAR}
container   = "8080"           # 容器内端口
type        = "http"           # http / https / tcp / udp
description = "Web 管理界面"    # 必填：安装向导逐行展示端口作用
```

`description` 用于安装向导的「端口与防火墙」区，帮助用户判断哪些端口需要开放防火墙、
创建上游或创建后端节点。缺少该字段的模板会被商店仓库规范检查判红；安装未声明作用
的旧应用时，界面会显示「未声明」。

## 环境变量规范

见 [环境变量统一规范](/reference/store-env)：

- 同名键覆盖
- 注释与自定义键保留
- 手动添加的服务与商店安装的服务共用同一套规范

## 相关

- [应用商店](/guide/store)
- [容器管理](/guide/container)
