// detect_container.go 网站服务的容器形态探测。
//
// 网站服务不一定装在宿主机：应用商店安装的 OpenResty、自建编排启动的
// nginx 都跑在 Docker 容器里。这类实例宿主机既无二进制也无对应进程，
// 只看原生口径会误判「未安装」，因此把 servicemgr 的容器口径并入检测。
package proxyserver

import (
	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

// containerStatuses 批量取容器形态状态（单次容器列表；Docker 不可达时为空）。
func containerStatuses() map[string]*servicemgrdata.Status {
	return servicemgr.Svc.ContainerStatuses(servers)
}

// mergeContainerStatus 把容器口径并入原生探测结果（并集语义）：
// 任一形态安装即 Installed，任一形态运行即 Running。
//
// 展示形态优先级：容器运行中 > 原生运行中 > 容器存在（已停止）> 原生已安装。
// 容器运行中优先，是因为容器形态宿主机通常毫无原生痕迹，标注容器名/镜像
// 才能让用户把「检测到的服务」与 Docker 里跑着的容器对应起来。
func mergeContainerStatus(name string, native proxyserverdata.ServerStatus,
	containers map[string]*servicemgrdata.Status) proxyserverdata.ServerStatus {
	c := containers[name]
	if c == nil || !c.Installed {
		if native.Installed {
			native.RunMode = servicemgrdata.ModeNative
		}
		return native
	}
	out := native
	out.Installed = true
	out.Running = native.Running || c.Running
	if c.Running || !native.Running {
		out.RunMode = servicemgrdata.ModeDocker
		if c.Container != nil {
			out.Container = c.Container.Name
			out.Image = c.Container.Image
		}
		return out
	}
	out.RunMode = servicemgrdata.ModeNative
	return out
}
