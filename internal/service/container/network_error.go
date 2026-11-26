// network_error.go 把 Docker 引擎的原始报错翻译成「站长能自救」的业务错误。
//
// 起因（ISSUE #118）：建网络失败时面板直接把引擎原话甩给用户 ——
//
//	创建网络失败: Error response from daemon: could not find an available,
//	non-overlapping IPv6 address pool among the defaults to assign to the network
//
// 这句话里没有「为什么」也没有「怎么办」：它没说是因为 daemon 没开 ipv6，
// 也没说该去哪儿开。用户只能来提 Issue。
//
// 做法是**按报错文本分类**而不是按调用位置分类：同一句「地址池没有可用网段」
// 在创建、更新、连接三条路径上都可能出现，分类只有一份，文案才不会有第二种口径。
// 分类失败（Docker 改了措辞）时保留引擎原文，宁可难懂也不丢信息 —— 这是
// 唯一的兜底纪律。
package container

import (
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// classifier 引擎报错分类规则：命中关键词 → 对应业务错误码与用户文案。
//
// 顺序即优先级：先判的最具体（如「IPv6 未启用」比「地址池没有」更靠前，
// 因为前者的提示直接指向解法）。
type classifier struct {
	keywords []string
	code     berrors.ErrorCode
	message  string
}

// networkErrorRules 网络相关报错的分类表（按优先级排列）。
//
// 文案统一遵守「为什么 + 怎么办」两段式：只说原因用户还是不知道下一步，
// 只说怎么办用户遇到别的情况就套不上了。
var networkErrorRules = []classifier{
	{
		// 默认 IPv6 地址池已分完 / 与已有网络不重叠的网段找不到。
		// 现实中最常见的成因是「没填子网、让 Docker 自己分配」+「daemon 的
		// fixed-cidr-v6 没配或已用满」，所以提示先指向「显式指定子网」这条
		// 用户马上能执行的动作。
		keywords: []string{
			`non-overlapping IPv6 address pool`,
			`could not find an available, non-overlapping IPv6`,
		},
		code: berrors.CodeDockerIPv6PoolExhausted,
		message: `Docker 找不到可用的 IPv6 网段：默认地址池已用尽或未配置。` +
			`请为本次创建显式填写 IPv6 子网（如 fd00:abcd::/64），` +
			`或在「Docker 配置」中设置 IPv6 地址池后重启 Docker`,
	},
	{
		// daemon 未开 ipv6：Docker 拒绝一切 IPv6 网络。
		keywords: []string{
			`IPv6 is not enabled`,
			`ipv6 is disabled`,
			`enable ipv6 in the daemon`,
		},
		code: berrors.CodeDockerIPv6Disabled,
		message: `Docker 守护进程未启用 IPv6，无法创建 IPv6 网络。` +
			`请到「Docker 配置」开启 IPv6 并重启 Docker 后重试`,
	},
	{
		keywords: []string{`overlaps with`, `pool overlaps`, `subnet overlaps`},
		code:     berrors.CodeDockerSubnetOverlap,
		message:  `子网与已有网络重叠，请改用未被占用的网段`,
	},
	{
		keywords: []string{`invalid subnet`, `invalid CIDR`, `invalid ipam`},
		code:     berrors.CodeDockerSubnetInvalid,
		message:  `子网或网关不合法，请检查 CIDR 写法（如 172.30.0.0/24）`,
	},
	{
		keywords: []string{`already exists`},
		code:     berrors.CodeDockerNetworkNameConflict,
		message:  `同名网络已存在，请换一个网络名或先删除已有网络`,
	},
	{
		keywords: []string{`has active endpoints`, `is in use`, `network is in use`},
		code:     berrors.CodeDockerNetworkInUse,
		message:  `网络正在被容器使用，请先断开网络内所有容器`,
	},
	{
		keywords: []string{`no such network`, `network not found`},
		code:     berrors.CodeDockerNetworkNotFound,
		message:  `网络不存在，请刷新后重试`,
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

// classifyNetworkError 把引擎报错翻译成带业务错误码的错误。
func classifyNetworkError(err error) error {
	return classifyWith(err, networkErrorRules)
}

// classifyWith 按规则表把引擎报错翻译成带业务错误码的错误（跨资源共用）。
//
// err 为 nil 时返回 nil（调用方不必先判空）；未命中任何规则时原样返回，
// 由上层兜底 —— 别为了「都带上码」而把未知错误伪装成已知错误。
func classifyWith(err error, rules []classifier) error {
	if err == nil {
		return nil
	}
	text := strings.ToLower(err.Error())
	for _, rule := range rules {
		for _, kw := range rule.keywords {
			if strings.Contains(text, strings.ToLower(kw)) {
				return berrors.Wrap(rule.code, rule.message, err)
			}
		}
	}
	return err
}
