// common_checks.go 常见运维隐患七项判定（checkCommon 的逐项实现）。
package systemcheck

import (
	"fmt"
	"strings"
)

// swapTotal 读取 swap 总量（字节）与条目数。
func swapTotal(p *probe) (uint64, int, bool) {
	content, ok := readProcFile(p, `/proc/swaps`)
	if !ok {
		return 0, 0, false
	}
	lines := nonEmptyLines(content)
	if len(lines) <= 1 {
		return 0, 0, true // 只有表头或空文件：确实没有 swap
	}
	var total uint64
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if kb, ok := firstUint([]string{fields[2]}); ok {
			total += kb * 1024
		}
	}
	return total, len(lines) - 1, true
}

// checkSwap swap 配置：无 swap 时 OOM 直接杀进程，小内存机器尤其危险。
func checkSwap(p *probe) []*Item {
	total, count, ok := swapTotal(p)
	if !ok {
		return nil // 读不到 /proc/swaps（非 Linux 或容器限制）：不猜测
	}
	if total > 0 {
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelOK,
			Title:    `正常：已启用 swap`,
			Detail:   fmt.Sprintf(`swap 共 %d 个、合计 %s`, count, humanBytes(total)),
			Target:   `swap`,
		}}
	}
	mem, hasMem := parseMemTotal(p)
	if hasMem && mem >= swapWarnMemoryBytes {
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelInfo,
			Title:    `未配置 swap`,
			Detail:   fmt.Sprintf(`物理内存 %s，无 swap 可以接受；但内存被吃满时内核会直接 OOM 杀进程`, humanBytes(mem)),
			Target:   `swap`,
			Advice:   `知悉即可；仍建议留 2~4 GiB swapfile 兜住偶发峰值`,
		}}
	}
	detail := `未配置 swap，内存不足时内核只能 OOM 杀进程（被杀的不一定是吃内存的进程）`
	if hasMem {
		detail = fmt.Sprintf(`物理内存仅 %s 且无 swap，内存不足时内核会直接 OOM 杀进程`, humanBytes(mem))
	}
	return []*Item{{
		Category: CategorySystem,
		Level:    LevelWarning,
		Title:    `未配置 swap`,
		Detail:   detail,
		Target:   `swap`,
		Advice:   `创建 swapfile：fallocate -l 2G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile，并写入 /etc/fstab；云主机可直接开启厂商提供的 swap`,
	}}
}

// checkTimeSync 时间同步：时间漂移会让 TLS 校验失败、日志时间错乱、数据库主从异常。
func checkTimeSync(p *probe) []*Item {
	out := strings.ToLower(runCmd(p, `timedatectl`, `show`, `--property=NTPSynchronized`, `--value`))
	if strings.Compare(out, ``) == 0 {
		// 探不到就不说话：容器 / 非 systemd 宿主上 timedatectl 本就不可用，
		// 报一条 info 等于给「确实没问题」的机器扣分（见 score.go 的扣分口径）。
		return nil
	}
	if strings.Compare(out, `no`) == 0 {
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelWarning,
			Title:    `系统时间未同步`,
			Detail:   `NTP 未同步：时间漂移会导致 TLS 证书校验失败、日志时间错乱、数据库主从延迟判定异常`,
			Target:   `ntp`,
			Advice:   `执行 timedatectl set-ntp true 开启自动同步，并确认 chrony / systemd-timesyncd 正在运行`,
		}}
	}
	return []*Item{{
		Category: CategorySystem,
		Level:    LevelOK,
		Title:    `正常：系统时间已同步`,
		Target:   `ntp`,
	}}
}

// checkCoreDump core dump 落地：core 文件动辄几个 GB，直接写进系统盘会吃满根分区。
func checkCoreDump(p *probe) []*Item {
	pattern, ok := readProcFile(p, `/proc/sys/kernel/core_pattern`)
	if !ok {
		return nil
	}
	value := strings.TrimSpace(pattern)
	// 管道（|systemd-coredump、|/usr/share/apport）由服务自己管容量与轮转；
	// /dev/null 等于关闭，两者都不会在系统盘里堆出大文件。
	if strings.Compare(value, ``) == 0 || strings.Contains(value, `|`) || strings.Contains(value, `/dev/null`) {
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelOK,
			Title:    `正常：core dump 不会写本机文件`,
			Detail:   fmt.Sprintf(`core_pattern=%s`, value),
			Target:   `core_pattern`,
		}}
	}
	return []*Item{{
		Category: CategorySystem,
		Level:    LevelWarning,
		Title:    `core dump 会写入本地文件`,
		Detail:   fmt.Sprintf(`core_pattern=%s 未走管道，进程崩溃时 core 文件可能有数 GB，直接写进系统盘吃满分区`, value),
		Target:   `core_pattern`,
		Advice:   `改为 kernel.core_pattern=|/bin/false 关闭，或 echo 0 > /proc/sys/kernel/core_pattern 之外还应限制 ulimit -c 0`,
	}}
}

// checkTempDirs /tmp 与 /var/tmp 是否与根分区共享空间（快满时临时文件会挤爆系统盘）。
func checkTempDirs(p *probe, mounts []mountEntry) []*Item {
	shared := make([]string, 0, 2)
	for _, dir := range []string{`/tmp`, `/var/tmp`} {
		if !isIndependentMount(mounts, dir) {
			shared = append(shared, dir)
		}
	}
	if len(shared) == 0 {
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelOK,
			Title:    `正常：临时目录为独立挂载`,
			Detail:   `/tmp 与 /var/tmp 均有独立挂载点，不占用根分区空间`,
			Target:   `/tmp`,
		}}
	}
	stat, err := p.Statfs(`/`)
	if err != nil || stat == nil || stat.Blocks == 0 {
		return nil // 根分区容量读不到就不下结论
	}
	total := stat.Blocks * stat.BlockSize
	used := (stat.Blocks - stat.BlocksFree) * stat.BlockSize
	pct := percent(used, total)
	detail := fmt.Sprintf(`%s 与根分区共享空间（根分区已用 %.1f%%）`, strings.Join(shared, `、`), pct)
	title := `临时目录未独立挂载`
	item := &Item{Category: CategorySystem, Level: LevelOK, Title: `正常：` + title, Detail: detail, Target: shared[0]}
	if pct >= DiskWarnPercent {
		item.Level = LevelWarning
		item.Title = title
		item.Advice = `给 /tmp 单独挂 tmpfs（如 tmpfs /tmp tmpfs defaults,noatime,size=2G 0 0），并清理 /tmp 与 /var/tmp 中的历史文件`
	}
	return []*Item{item}
}

// checkResolv resolv.conf 异常：没有可用 nameserver 时整机域名解析全断。
func checkResolv(p *probe) []*Item {
	content, ok := readProcFile(p, `/etc/resolv.conf`)
	if !ok {
		return nil
	}
	servers := nameservers(content)
	switch {
	case len(servers) == 0:
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelWarning,
			Title:    `/etc/resolv.conf 没有 nameserver`,
			Detail:   `文件中没有任何 nameserver 行，域名解析会全部失败（面板下载、证书续期、软件源都会受影响）`,
			Target:   `/etc/resolv.conf`,
			Advice:   `补上可用 DNS（如 nameserver 223.5.5.5 / 1.1.1.1），或确认 systemd-resolved / NetworkManager 正在管理该文件`,
		}}
	case isLoopbackOnly(servers) && strings.Compare(runCmd(p, `systemctl`, `is-active`, `systemd-resolved`), `active`) != 0:
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelWarning,
			Title:    `nameserver 指向本机但 systemd-resolved 未运行`,
			Detail:   `resolv.conf 只含 127.0.0.53（systemd-resolved 的本地监听地址），但 systemd-resolved 未处于 active，解析必然失败`,
			Target:   `/etc/resolv.conf`,
			Advice:   `systemctl enable --now systemd-resolved，或把 resolv.conf 改为真实上游 DNS`,
		}}
	}
	// 不展示具体 nameserver：正常机器上这行只是噪音
	return []*Item{{
		Category: CategorySystem,
		Level:    LevelOK,
		Title:    `正常：DNS 配置可用`,
		Detail:   fmt.Sprintf(`resolv.conf 中有 %d 个 nameserver`, len(servers)),
		Target:   `/etc/resolv.conf`,
	}}
}

// checkRaid 软件 RAID 降级：/proc/mdstat 里出现 [_] 或 (F) 说明阵列已经缺盘。
func checkRaid(p *probe) []*Item {
	content, ok := readProcFile(p, `/proc/mdstat`)
	if !ok {
		return nil // 多数机器没用 md，不存在就不产出 item
	}
	degraded := make([]string, 0, 2)
	for _, line := range nonEmptyLines(content) {
		if strings.Contains(line, `[`) && (strings.Contains(line, `_`) || strings.Contains(line, `(F)`)) {
			degraded = append(degraded, strings.TrimSpace(line))
		}
	}
	if len(degraded) == 0 {
		return []*Item{{
			Category: CategorySystem,
			Level:    LevelOK,
			Title:    `正常：软件 RAID 阵列健康`,
			Detail:   `mdstat 中未发现降级或缺盘标记`,
			Target:   `/proc/mdstat`,
		}}
	}
	return []*Item{{
		Category: CategorySystem,
		Level:    LevelError,
		Title:    `软件 RAID 阵列已降级`,
		Detail:   fmt.Sprintf(`mdstat 出现缺盘/故障标记：%s —— 再坏一块就会丢数据`, strings.Join(degraded, `; `)),
		Target:   `/proc/mdstat`,
		Advice:   `立即用 mdadm --detail /dev/mdX 确认掉盘位置并更换硬盘，重建期间避免重启与高负载`,
	}}
}

// checkOOMKill 近 7 天是否发生过 OOM kill（只报「有」，没有就不产出 item）。
func checkOOMKill(p *probe) []*Item {
	out := runCmd(p, `journalctl`, `-k`, `-p`, `err`, `--since`, `-7 days`,
		`--no-pager`, `-n`, `1`, `--grep`, `Out of memory`)
	if strings.Compare(out, ``) == 0 {
		return nil
	}
	return []*Item{{
		Category: CategorySystem,
		Level:    LevelInfo,
		Title:    `近 7 天出现过 OOM kill`,
		Detail:   `内核日志中有 Out of memory 记录：内存不足或未配 swap 时内核会直接杀进程，被杀的可能是在跑业务的进程`,
		Target:   `oom`,
		Advice:   `结合内存用量排查常驻进程（或补充 swap），必要时给关键服务加内存上限与重启策略`,
	}}
}

// nameservers 取出 resolv.conf 里所有 nameserver 地址。
func nameservers(content string) []string {
	servers := make([]string, 0, 2)
	for _, line := range nonEmptyLines(content) {
		if strings.HasPrefix(line, `#`) || strings.HasPrefix(line, `;`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.Compare(fields[0], `nameserver`) == 0 {
			servers = append(servers, fields[1])
		}
	}
	return servers
}

// isLoopbackOnly 是否只配了 systemd-resolved 的本地监听地址。
func isLoopbackOnly(servers []string) bool {
	for _, server := range servers {
		if strings.Compare(server, `127.0.0.53`) != 0 {
			return false
		}
	}
	return len(servers) > 0
}

// nonEmptyLines 去掉空行与行尾回车（保留原始缩进给调用方自行 TrimSpace）。
func nonEmptyLines(content string) []string {
	lines := make([]string, 0, 8)
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.Compare(strings.TrimSpace(line), ``) == 0 {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}
