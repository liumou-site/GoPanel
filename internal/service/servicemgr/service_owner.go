// service_owner.go 服务实例归属判定（避免同一实例在面板上出现两行）。
//
// 一个服务实例可能被多个清单条目同时命中：Debian 系的 MariaDB 既提供
// /usr/sbin/mariadbd，也提供指向它的 /usr/sbin/mysqld；systemd 里
// mysql.service 更是 mariadb.service 的软链。于是 mysql 与 mariadb 两个条目
// 会同时判定为「已安装且运行中」，纳管列表里同一套数据库就出现两行。
//
// 这里按「解析软链后的真实 unit 文件 / 真实二进制 / 容器镜像」确定实例归属，
// 只让归属条目进入纳管列表。判定复用调用方已探测到的状态，
// 不额外执行 systemctl 或容器列表查询。
package servicemgr

import (
	"os"
	"path/filepath"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// OwnerEntry 返回该条目命中的服务实例实际归属的清单条目名；
// 未安装（没命中任何实例）返回空串，归属自己时返回 name。
//
// st 传入调用方已探测到的状态可避免重复探测；传 nil 时本方法自行探测。
func (s *Service) OwnerEntry(name string, st *servicemgrdata.Status) string {
	entry := findEntry(name)
	if entry == nil {
		return ``
	}
	if st == nil {
		st = s.StatusWithSelection(name, ``)
	}
	if st == nil || !st.Installed {
		return ``
	}
	// 容器形态：镜像决定归属
	if strings.Compare(st.RunMode, servicemgrdata.ModeDocker) == 0 {
		if st.Container == nil {
			return entry.Name
		}
		return ownerByImage(st.Container.Image, entry)
	}
	// 原生形态：unit 文件解析软链后的名字决定归属
	if real := realUnitFile(st.Unit); strings.Compare(real, ``) != 0 {
		return ownerByPrimaryUnit(filepath.Base(real), entry)
	}
	// 无 unit（裸二进制运行）时退回二进制：同样解析软链
	// （Debian 下 /usr/sbin/mysqld 就是 mariadbd 的软链）
	if bin := s.binPath(entry.Binaries); strings.Compare(bin, ``) != 0 {
		return ownerByPrimaryBinary(filepath.Base(realPathOf(bin)), entry)
	}
	return entry.Name
}

// ownerByPrimaryUnit 找出「主 unit 就是这个 unit 文件」的条目；
// 没有更匹配的则归当前条目。
func ownerByPrimaryUnit(unitFile string, current *servicemgrdata.Entry) string {
	for _, other := range catalog {
		if len(other.Units) == 0 {
			continue
		}
		if strings.Compare(filepath.Base(other.Units[0]), unitFile) == 0 {
			return other.Name
		}
	}
	return current.Name
}

// ownerByPrimaryBinary 找出「主二进制就是这个二进制」的条目；
// 没有更匹配的则归当前条目。
func ownerByPrimaryBinary(binary string, current *servicemgrdata.Entry) string {
	for _, other := range catalog {
		if len(other.Binaries) == 0 {
			continue
		}
		if strings.Compare(filepath.Base(other.Binaries[0]), binary) == 0 {
			return other.Name
		}
	}
	return current.Name
}

// ownerByImage 容器实例归属：谁的「主镜像提示词」出现在镜像名里就归谁。
func ownerByImage(image string, current *servicemgrdata.Entry) string {
	lower := strings.ToLower(image)
	for _, other := range catalog {
		if len(other.ImageHints) == 0 {
			continue
		}
		if strings.Contains(lower, strings.ToLower(other.ImageHints[0])) {
			return other.Name
		}
	}
	return current.Name
}

// realUnitFile 返回 unit 文件解析软链后的真实路径；找不到返回空串。
func realUnitFile(unit string) string {
	if strings.Compare(unit, ``) == 0 {
		return ``
	}
	for _, p := range unitCandidates([]string{unit}) {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		return realPathOf(p)
	}
	return ``
}

// realPathOf 解析软链得到真实路径（解析失败时返回原路径）
func realPathOf(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}
