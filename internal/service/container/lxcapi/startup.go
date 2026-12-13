// startup.go LXC 容器开机自启与启动顺序查询 / 更新。
//
// 启动策略只影响宿主机下次启动，修改时不需要停止或重启容器；运行态
// lxc-autostart 会在宿主机启动时读取最新 config 按 order 升序执行。
package lxcapi

import (
	"fmt"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// InspectContainerStartup 读取 LXC 容器开机自启与启动顺序。
func InspectContainerStartup(name string) (containerdata.LXCStartupInfo, error) {
	name = strings.TrimSpace(name)
	if !validContainerName(name) {
		return containerdata.LXCStartupInfo{}, fmt.Errorf(`容器名非法`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return containerdata.LXCStartupInfo{}, err
	}
	if !exists {
		return containerdata.LXCStartupInfo{}, fmt.Errorf(`容器不存在: %s`, name)
	}
	spec := readStartupSpec(readContainerConfig(name))
	return containerdata.LXCStartupInfo{
		Name: name, OnBoot: spec.OnBoot, StartOrder: spec.Order, DelaySeconds: spec.DelaySeconds,
	}, nil
}

// UpdateContainerStartup 调整 LXC 容器开机自启与启动顺序。
func UpdateContainerStartup(opt containerdata.LXCStartupUpdate) (containerdata.LXCStartupInfo, error) {
	name := strings.TrimSpace(opt.Name)
	if !validContainerName(name) {
		return containerdata.LXCStartupInfo{}, fmt.Errorf(`容器名非法`)
	}
	if err := validateStartupUpdate(opt); err != nil {
		return containerdata.LXCStartupInfo{}, err
	}
	exists, err := containerExists(name)
	if err != nil {
		return containerdata.LXCStartupInfo{}, err
	}
	if !exists {
		return containerdata.LXCStartupInfo{}, fmt.Errorf(`容器不存在: %s`, name)
	}
	existing := readStartupSpec(readContainerConfig(name))
	spec := startupSpec{OnBoot: opt.OnBoot, DelaySeconds: existing.DelaySeconds}
	if spec.DelaySeconds <= 0 {
		spec.DelaySeconds = defaultStartupDelay
	}
	if spec.OnBoot {
		spec.Order = opt.StartOrder
	}
	if err := rewriteStartupConfig(name, spec); err != nil {
		return containerdata.LXCStartupInfo{}, fmt.Errorf(`写入启动策略失败: %w`, err)
	}
	return InspectContainerStartup(name)
}
