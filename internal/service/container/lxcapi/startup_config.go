// startup_config.go LXC 容器开机自启与启动顺序的 config 读写。
//
// 只管理 lxc.start.auto / lxc.start.order / lxc.start.delay 三个键，
// 保留 include、网络、磁盘挂载与其他自定义配置。修改只写配置，不重启容器，
// 与 PVE 调整 onboot / startup 的行为一致，下次宿主机启动时生效。
package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

const defaultStartupDelay = 5

type startupSpec struct {
	OnBoot       bool
	Order        int
	DelaySeconds int
}

var startupConfigKeys = map[string]bool{
	`lxc.start.auto`:  true,
	`lxc.start.order`: true,
	`lxc.start.delay`: true,
}

// readStartupSpec 解析容器 config 中的自启与启动顺序。
func readStartupSpec(cfg containerConfig) startupSpec {
	return startupSpec{
		OnBoot:       parseStartupBool(cfg.values[`lxc.start.auto`]),
		Order:        parseStartupInt(cfg.values[`lxc.start.order`]),
		DelaySeconds: parseStartupInt(cfg.values[`lxc.start.delay`]),
	}
}

func parseStartupBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case `1`, `true`, `yes`, `on`:
		return true
	default:
		return false
	}
}

func parseStartupInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// startupLabels 把自启状态写入 Labels，供列表 / 详情直接读取。
func startupLabels(cfg containerConfig) map[string]string {
	spec := readStartupSpec(cfg)
	labels := map[string]string{containerdata.LabelLXCStartOnBoot: `0`}
	if spec.OnBoot {
		labels[containerdata.LabelLXCStartOnBoot] = `1`
		labels[containerdata.LabelLXCStartOrder] = strconv.Itoa(spec.Order)
	}
	return labels
}

// startupConfigLines 生成 PVE 风格的 onboot + startup 配置行。
func startupConfigLines(spec startupSpec) []string {
	if !spec.OnBoot {
		return nil
	}
	delay := spec.DelaySeconds
	if delay <= 0 {
		delay = defaultStartupDelay
	}
	return []string{
		`lxc.start.auto = 1`,
		`lxc.start.order = ` + strconv.Itoa(spec.Order),
		`lxc.start.delay = ` + strconv.Itoa(delay),
	}
}

// rewriteStartupConfig 修改容器 config 的自启与启动顺序。
func rewriteStartupConfig(name string, spec startupSpec) error {
	path := filepath.Join(lxcPath(), name, `config`)
	// #nosec G304 -- 固定 LXC 目录与已校验容器名拼接。
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := make([]string, 0, 64)
	for _, line := range strings.Split(string(b), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, `#`) || strings.Compare(trim, ``) == 0 {
			lines = append(lines, line)
			continue
		}
		key, _, ok := strings.Cut(trim, `=`)
		if ok && startupConfigKeys[strings.TrimSpace(key)] {
			continue
		}
		lines = append(lines, line)
	}
	lines = append(lines, startupConfigLines(spec)...)
	data := strings.Join(lines, "\n")
	if !strings.HasSuffix(data, "\n") {
		data += "\n"
	}
	// #nosec G306 G703 -- LXC 配置固定 0640，路径由已校验容器名拼接。
	return os.WriteFile(path, []byte(data), 0o640)
}

// validateStartupUpdate 校验启动顺序；未开启自启时 order 会被清空。
func validateStartupUpdate(opt containerdata.LXCStartupUpdate) error {
	if !opt.OnBoot {
		return nil
	}
	if opt.StartOrder < containerdata.LXCStartOrderMin || opt.StartOrder > containerdata.LXCStartOrderMax {
		return fmt.Errorf(`启动顺序须在 %d-%d 之间`, containerdata.LXCStartOrderMin, containerdata.LXCStartOrderMax)
	}
	return nil
}
