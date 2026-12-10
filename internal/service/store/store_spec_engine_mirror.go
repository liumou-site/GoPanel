// store_spec_engine_mirror.go 应用描述里的 engine_mirror 字段校验。
//
// engine_mirror 声明「这个应用装完后，面板应把 Docker 镜像加速池初始化到
// 它自己的镜像配置里」。目前支持两个宿主级容器引擎：
//   - podman：写 registries.conf（面板安装的是自带配置目录的静态包）；
//   - kiri：写 Kiri 的 daemon.json（registry-mirrors）。
//
// 值留空表示不做任何处理；未知值直接拒绝，避免应用作者写错后安装静默跳过。
package service

import (
	"fmt"
	"strings"
)

const (
	storeEngineKindPodman = `podman`
	storeEngineKindKiri   = `kiri`
)

// normalizeStoreEngineMirror 归一化并校验 engine_mirror 声明。
func normalizeStoreEngineMirror(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case ``:
		return ``, nil
	case storeEngineKindPodman, storeEngineKindKiri:
		return v, nil
	default:
		return ``, fmt.Errorf(`engine_mirror=%q 非法（只接受 podman / kiri，留空表示不初始化镜像加速）`, raw)
	}
}
