// volume_error.go 卷相关引擎报错的业务化翻译。
//
// 口径与 network_error.go 一致：只说「为什么 + 怎么办」，分类失败时保留引擎
// 原文（宁可难懂也不丢信息）。分类表独立一份是因为卷的报错语义完全不同：
// 网络被占用可以说「先断开容器」，卷被占用必须说「数据会一起删掉，先停容器」。
package container

import (
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// volumeErrorRules 卷相关报错分类表（顺序即优先级）。
var volumeErrorRules = []classifier{
	{
		// 引擎：`remove <name>: volume is in use - [<容器ID>]`
		keywords: []string{`volume is in use`, `is in use`, `in use by`},
		code:     berrors.CodeDockerVolumeInUse,
		message:  `卷正在被容器使用，请先停止或删除引用它的容器（卷内数据会一并删除）`,
	},
	{
		keywords: []string{`no such volume`, `volume not found`},
		code:     berrors.CodeDockerVolumeNotFound,
		message:  `卷不存在，可能已被删除，请刷新后重试`,
	},
	{
		// 引擎：`error looking up volume plugin <driver>: plugin "<driver>" not found`
		keywords: []string{
			`error looking up volume plugin`,
			`no such plugin`,
			`plugin not found`,
			`driver not found`,
		},
		code:    berrors.CodeDockerVolumeDriverUnavailable,
		message: `卷驱动插件不可用：Docker 找不到对应驱动，请先在宿主机安装并启动该卷驱动插件`,
	},
	{
		keywords: []string{
			`cannot connect to the docker daemon`,
			`is the docker daemon running`,
			`connection refused`,
		},
		code:    berrors.CodeDockerDaemonUnavailable,
		message: `Docker 引擎不可用，请确认 Docker 已启动且 socket 可访问`,
	},
}

// classifyVolumeError 把卷相关引擎报错翻译成带业务错误码的错误。
func classifyVolumeError(err error) error {
	return classifyWith(err, volumeErrorRules)
}
