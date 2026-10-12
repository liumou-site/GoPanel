# 环境变量统一规范

编排项目（应用商店安装或手动添加）的环境变量统一以项目根目录的明文 **`.env`** 为准。

> 完整规范见仓库文档
> [`docs/store/env-file.md`](https://cnb.cool/liumou_site/Panel/GoPanel/-/blob/master/docs/store/env-file.md)。

## 基本规则

| 规则 | 说明 |
|------|------|
| 明文落盘 | `.env` 为唯一来源，面板内直接编辑 |
| 同名键覆盖 | 面板写入的值覆盖文件中已有同名键 |
| 保留注释与自定义键 | 未涉及的注释、空行与自定义键原样保留 |
| `.env.example` 同步 | 保存 `.env` 时同步刷新 `.env.example` |
| 规范统一 | 手动添加的服务与商店安装的服务共用同一套规范 |

## 面板内的操作位置

「容器 → 编排项目 → 环境变量」Tab。

## 相关

- [应用商店](/guide/store)
- [容器管理](/guide/docker)
- [应用商店规范](/reference/store-spec)
