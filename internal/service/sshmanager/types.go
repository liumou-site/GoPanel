// Package sshmanager 宿主机 SSH 管理。
//
// 设计目标（参考 1Panel 的「主机 → SSH 管理」）：
//   - SSH 登录日志：解析系统认证日志（secure / auth.log / wtmp），
//     展示成功与失败的登录记录，便于发现爆破与异常来源；
//   - SSH 密钥管理：读写 root（或指定用户）的 authorized_keys，
//     支持录入公钥、生成密钥对、启停与删除；
//   - SSH 私钥管理：在线生成密钥对并把私钥落盘到目标用户 ~/.ssh
//     （权限 600、属主一致），支持查看、下载与删除；
//   - root 登录权限：解析并安全改写 sshd_config 的 PermitRootLogin，
//     提供「禁止 / 仅密钥 / 允许」三种档位；
//   - 登录白名单：解析并改写 AllowUsers / DenyUsers，
//     限制可登录的系统账号（与面板自身的 IP 白名单相互独立）。
//
// 纯命令行 + 纯文本实现，不依赖 CGO；部署形态为二进制宿主机安装，
// 面板直接管理本机 SSH。
//
// 数据结构统一定义在 internal/model/ssh（四文件分块），本包直接引用。
package sshmanager

import "errors"

// ErrNotAvailable 当前环境未检测到可用的 SSH 服务
var ErrNotAvailable = errors.New(`当前环境未检测到 sshd 服务`)

// ErrInvalidInput 参数不合法
var ErrInvalidInput = errors.New(`参数不合法`)

// ErrNotFound 目标记录/文件不存在
var ErrNotFound = errors.New(`目标不存在`)

// ErrPermission 权限不足或文件只读
var ErrPermission = errors.New(`权限不足，无法修改 SSH 配置`)

// ErrRootLoginNotAllowed root 登录档位超出全局登录方式允许的子集
var ErrRootLoginNotAllowed = errors.New(`全局登录方式为仅密钥登录，root 不能开启密码登录`)
