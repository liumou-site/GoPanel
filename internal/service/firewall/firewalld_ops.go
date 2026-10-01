// firewalld_ops.go firewalld 后端规则删除与启停。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou.site/GoPanel/internal/model/firewall"
)

func (b *firewalldBackend) Remove(rule *firewalldata.Rule) error {
	zone := rule.Zone
	if zone == `` {
		zone = b.defaultZone()
	}
	switch {
	case strings.HasPrefix(rule.Raw, `rule `):
		if _, err := b.runner.Output(b.cmd, `--zone`, zone, `--permanent`, `--remove-rich-rule=`+rule.Raw); err != nil {
			return err
		}
	case rule.Source != `` && rule.Port == ``:
		if _, err := b.runner.Output(b.cmd, `--zone`, zone, `--permanent`, `--remove-source=`+rule.Source); err != nil {
			return err
		}
	default:
		if _, err := b.runner.Output(b.cmd, `--zone`, zone, `--permanent`, `--remove-port=`+portProto(rule)); err != nil {
			return err
		}
	}
	if result, runErr := b.runner.Run(b.cmd, `--reload`); runErr != nil || result.ExitCode != 0 {
		warnCommand(`firewalld 规则删除后重载失败`, result, runErr)
	}
	return nil
}

// Enable 开启 firewalld（同时设为开机自启）
func (b *firewalldBackend) Enable() error {
	if _, err := b.runner.Run(`systemctl`, `enable`, `--now`, `firewalld`); err != nil {
		return err
	}
	return nil
}

// Disable 关闭 firewalld
func (b *firewalldBackend) Disable() error {
	if _, err := b.runner.Run(`systemctl`, `disable`, `--now`, `firewalld`); err != nil {
		return err
	}
	return nil
}

// Restart 重启 firewalld
func (b *firewalldBackend) Restart() error {
	_, err := b.runner.Run(`systemctl`, `restart`, `firewalld`)
	return err
}
