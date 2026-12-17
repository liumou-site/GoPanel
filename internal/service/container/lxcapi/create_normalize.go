// create_normalize.go 创建参数归一化，单独成文件避免主参数定义过长。
package lxcapi

import (
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func (o CreateContainerOptions) normalized() CreateContainerOptions {
	out := o
	out.Name = strings.TrimSpace(out.Name)
	out.Hostname = strings.TrimSpace(out.Hostname)
	if strings.Compare(out.Hostname, ``) == 0 {
		out.Hostname = out.Name
	}
	out.Cores = evenOr(out.Cores, defaultCores)
	out.MemoryMB = evenOr(out.MemoryMB, defaultMemoryMB)
	out.SwapMB = evenOr(out.SwapMB, defaultSwapMB)
	// 系统磁盘：0 取默认 10 GiB；负值不会到这里（validate 已拦截）。
	if out.RootfsSizeGB <= 0 {
		out.RootfsSizeGB = defaultRootfsSizeGB
	}
	out.DiskDir = strings.TrimSpace(out.DiskDir)
	if strings.Compare(out.DiskDir, ``) == 0 {
		out.DiskDir = lxcDiskRoot()
	}
	out.Nameserver = strings.TrimSpace(out.Nameserver)
	if strings.Compare(out.Nameserver, ``) == 0 {
		out.Nameserver = defaultContainerNameserver()
	}
	nw := NetworkOptions{}
	if o.Network != nil {
		nw = *o.Network
	}
	nw.Bridge = strings.TrimSpace(nw.Bridge)
	nw.LinkType = strings.ToLower(strings.TrimSpace(nw.LinkType))
	if strings.Compare(nw.LinkType, ``) == 0 {
		nw.LinkType = LinkTypeVeth
	}
	nw.Mode = strings.ToLower(strings.TrimSpace(nw.Mode))
	if strings.Compare(nw.Mode, ``) == 0 {
		nw.Mode = NetModeDHCP
	}
	nw.IP = strings.TrimSpace(nw.IP)
	nw.Gateway = strings.TrimSpace(nw.Gateway)
	nw.MAC = strings.TrimSpace(nw.MAC)
	out.Network = &nw
	if out.OnBoot {
		if out.StartOrder == 0 {
			out.StartOrder = containermodel.LXCStartOrderDefault
		}
	} else {
		out.StartOrder = 0
	}
	for i := range out.Disks {
		out.Disks[i].Name = strings.TrimSpace(out.Disks[i].Name)
		out.Disks[i].Target = strings.TrimSpace(out.Disks[i].Target)
		// 目标路径非空即表示创建时挂载，避免调用方漏传 attach。
		if strings.Compare(out.Disks[i].Target, ``) != 0 {
			out.Disks[i].Attach = true
		}
	}
	for i := range out.Binds {
		out.Binds[i].Source = strings.TrimSpace(out.Binds[i].Source)
		out.Binds[i].Target = strings.TrimSpace(out.Binds[i].Target)
	}
	return out
}

// evenOr 把 n 取成不小于 2 的偶数；n<=0 时返回 def。
func evenOr(n, def int) int {
	if n <= 0 {
		return def
	}
	if n%2 != 0 {
		n++
	}
	return n
}
