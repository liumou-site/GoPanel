// firewalld_ops.go firewalld 后端规则删除与启停。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

func (b *firewalldBackend) Remove(rule *firewalldata.Rule) error {
	zone := rule.Zone
	if strings.Compare(zone, ``) == 0 {
		zone = b.defaultZone()
	}
	switch {
	case strings.HasPrefix(rule.Raw, `rule `):
		if _, err := b.runner.Output(b.cmd, `--zone`, zone, `--permanent`, `--remove-rich-rule=`+rule.Raw); err != nil {
			return err
		}
	case strings.Compare(rule.Source, ``) != 0 && strings.Compare(rule.Port, ``) == 0:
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
	_, err := b.runner.RunLogged(
		`开启 firewalld`, `systemctl`, `enable`, `--now`, `firewalld`,
	)
	return err
}

// Disable 关闭 firewalld
func (b *firewalldBackend) Disable() error {
	_, err := b.runner.RunLogged(
		`关闭 firewalld`, `systemctl`, `disable`, `--now`, `firewalld`,
	)
	return err
}

// Restart 重启 firewalld
func (b *firewalldBackend) Restart() error {
	_, err := b.runner.RunLogged(
		`重启 firewalld`, `systemctl`, `restart`, `firewalld`,
	)
	return err
}
