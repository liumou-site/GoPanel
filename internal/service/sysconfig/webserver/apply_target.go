// apply_target.go 落盘目标的检查与重载：按目标类型（nginx/openresty/caddy）
// 与运行方式（native / docker）分派命令。
//   - 检查：native 走本机二进制（nginx -t / openresty -t / caddy validate），
//     docker 走容器内命令；
//   - 重载：native 走 systemctl reload（失败回退 restart，与 servicemgr 一致），
//     docker 走容器内命令（nginx -s reload / caddy reload）。
package webserver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

// checkTarget 目标服务配置语法检查。
func checkTarget(target *Target) error {
	if target.RunMode == servicemgrdata.ModeDocker {
		out, code, err := checkInContainer(target)
		if err != nil {
			return fmt.Errorf(`容器内配置检查失败: %w`, err)
		}
		if code != 0 {
			return fmt.Errorf(`容器内配置检查未通过: %s`, out)
		}
		return nil
	}
	bin := servicemgr.Svc.NativeBinaryPath(target.Kind)
	if strings.Compare(bin, ``) == 0 {
		return errors.New(`未找到 ` + target.Kind + ` 的可执行文件，无法做配置检查`)
	}
	args := []string{`-t`}
	if strings.Compare(target.Kind, KindCaddy) == 0 {
		// --adapter caddyfile 显式指定适配器：主配置文件名固定为 Caddyfile，
		// 但显式声明可避免日后改名为非约定名时 Caddy 无法识别格式。
		args = []string{`validate`, `--adapter`, `caddyfile`, `--config`, filepath.Join(target.ConfDir, CaddyMainName)}
	}
	res := gcsexec.Run(15, bin, args...)
	if res.Err != nil && strings.Compare(strings.TrimSpace(res.Output), ``) == 0 {
		return fmt.Errorf(`配置检查执行失败: %v`, res.Err)
	}
	// nginx -t 语法错误时输出到 stdout/stderr 且退出码非 0（gcs 合并输出）
	if res.Err != nil {
		return fmt.Errorf(`配置检查未通过: %s`, strings.TrimSpace(res.Output))
	}
	return nil
}

// execRef 容器 exec 路由引用：优先容器 ID（全局唯一，跨引擎同名容器不歧义），
// ID 缺失时回退容器名。
func execRef(target *Target) string {
	if strings.Compare(target.ContainerID, ``) != 0 {
		return target.ContainerID
	}
	return target.Container
}

// checkInContainer 容器内配置检查（openresty 优先 openresty 命令，退出码 127 回退 nginx）。
func checkInContainer(target *Target) (string, int, error) {
	name := execRef(target)
	switch target.Kind {
	case KindCaddy:
		return servicemgr.Svc.ContainerExec(name, []string{`caddy`, `validate`, `--adapter`, `caddyfile`, `--config`, caddyMainFileLogical(target)})
	case KindOpenResty:
		out, code, err := servicemgr.Svc.ContainerExec(name, []string{`openresty`, `-t`})
		if code == 127 || (err != nil && code == -1) {
			return servicemgr.Svc.ContainerExec(name, []string{`nginx`, `-t`})
		}
		return out, code, err
	default:
		return servicemgr.Svc.ContainerExec(name, []string{`nginx`, `-t`})
	}
}

// reloadTarget 重载目标服务。
func reloadTarget(target *Target) error {
	if target.RunMode == servicemgrdata.ModeDocker {
		return reloadInContainer(target)
	}
	return servicemgr.Svc.Action(target.Kind, `reload`)
}

// reloadInContainer 容器内重载。
func reloadInContainer(target *Target) error {
	name := execRef(target)
	var cmd []string
	switch target.Kind {
	case KindCaddy:
		cmd = []string{`caddy`, `reload`, `--config`, caddyMainFileLogical(target)}
	case KindOpenResty:
		cmd = []string{`openresty`, `-s`, `reload`}
	default:
		cmd = []string{`nginx`, `-s`, `reload`}
	}
	out, code, err := servicemgr.Svc.ContainerExec(name, cmd)
	if (code == 127 || (err != nil && code == -1)) && strings.Compare(target.Kind, KindOpenResty) == 0 {
		out, code, err = servicemgr.Svc.ContainerExec(name, []string{`nginx`, `-s`, `reload`})
	}
	if err != nil {
		return fmt.Errorf(`容器内重载失败: %w`, err)
	}
	if code != 0 {
		return fmt.Errorf(`容器内重载失败（退出码 %d）: %s`, code, out)
	}
	return nil
}

// caddyMainFileLogical 容器内主 Caddyfile 逻辑路径。
func caddyMainFileLogical(target *Target) string {
	base := filepath.ToSlash(target.LogicalDir)
	if strings.Compare(base, ``) == 0 {
		base = `/etc/caddy`
	}
	return base + `/Caddyfile`
}

// caddyImportPattern 主 Caddyfile 中面板站点片段的 import 标记
var caddyImportPattern = regexp.MustCompile(`(?m)^\s*import\s+\*\.caddyfile\s*$`)

// ensureCaddyImport 确保主 Caddyfile 引入面板托管的站点片段（import *.caddyfile）。
// 主文件缺失时生成最小骨架（全局块 + import）；已存在但不含 import 时在文件尾追加。
func ensureCaddyImport(target *Target) error {
	if strings.Compare(strings.TrimSpace(target.ConfDir), ``) == 0 {
		return errors.New(`caddy 配置目录未知，无法写入站点片段`)
	}
	if err := os.MkdirAll(target.ConfDir, 0o750); err != nil {
		return fmt.Errorf(`创建 caddy 配置目录失败: %w`, err)
	}
	mainFile := filepath.Join(target.ConfDir, CaddyMainName)
	// #nosec G304 -- 路径为目标站点配置目录下的固定主配置名
	existing, err := os.ReadFile(mainFile)
	switch {
	case os.IsNotExist(err):
		content := "# 主 Caddyfile（GoPanel 生成）\nimport *.caddyfile\n"
		if err := os.WriteFile(mainFile, []byte(content), 0o600); err != nil {
			return fmt.Errorf(`生成主 Caddyfile 失败: %w`, err)
		}
	case err != nil:
		return fmt.Errorf(`读取主 Caddyfile 失败: %w`, err)
	case !caddyImportPattern.Match(existing):
		// 只在缺失时追加，幂等且不改动用户既有站点
		// #nosec G304 -- 路径为目标站点配置目录下的固定主配置名
		f, ferr := os.OpenFile(mainFile, os.O_APPEND|os.O_WRONLY, 0o600)
		if ferr != nil {
			return fmt.Errorf(`追加主 Caddyfile import 失败: %w`, ferr)
		}
		defer func() { _ = f.Close() }()
		if _, werr := f.WriteString("\n# 面板托管的站点片段（GoPanel 站点管理）\nimport *.caddyfile\n"); werr != nil {
			return fmt.Errorf(`追加主 Caddyfile import 失败: %w`, werr)
		}
	}
	return nil
}

// nginxIncludeWarning 检查主配置是否引入了站点目录（缺失时返回提示，正常返回空）。
// 只做检测不改动主配置——主配置属于用户资产，面板不做静默修改。
// 直接读宿主机主配置（原生安装目标；读不到时不打扰用户）。
func nginxIncludeWarning(kind, confDir string) string {
	if strings.Compare(kind, KindCaddy) == 0 {
		return ``
	}
	for _, entry := range servicemgr.Catalog() {
		if strings.Compare(entry.Name, kind) != 0 {
			continue
		}
		for _, spec := range entry.ConfigFiles {
			data, err := os.ReadFile(globResolveOne(spec.Path))
			if err != nil {
				continue
			}
			needle := filepath.ToSlash(strings.TrimSuffix(confDir, `/`)) + `/*.conf`
			content := string(data)
			if strings.Contains(content, needle) ||
				strings.Contains(content, `sites-enabled/*`) ||
				strings.Contains(content, `conf.d/*.conf`) {
				return ``
			}
			return `主配置 ` + spec.Path + ` 未 include ` + needle +
				`，落盘的站点配置不会生效，请检查主配置`
		}
	}
	return ``
}

// nginxIncludeWarningForTarget 按目标形态检查主配置是否 include 站点目录。
// native 读宿主机主配置；docker 读容器内主配置（宿主机映射优先，Docker API/exec
// 兜底），include 判定用容器内逻辑路径——宿主路径直查对容器目标不适用。
func nginxIncludeWarningForTarget(target *Target, files []servicemgrdata.ConfigFile) string {
	if strings.Compare(target.Kind, KindCaddy) == 0 {
		return ``
	}
	if target.RunMode != servicemgrdata.ModeDocker {
		return nginxIncludeWarning(target.Kind, target.ConfDir)
	}
	needle := filepath.ToSlash(strings.TrimSuffix(target.LogicalDir, `/`)) + `/*.conf`
	for _, spec := range files {
		content, ok := readMainConfig(target, spec)
		if !ok {
			continue
		}
		if strings.Contains(content, needle) ||
			strings.Contains(content, `sites-enabled/*`) ||
			strings.Contains(content, `conf.d/*.conf`) {
			return ``
		}
		return `主配置 ` + spec.Path + ` 未 include ` + needle +
			`，落盘的站点配置不会生效，请检查容器内主配置`
	}
	return ``
}

// readMainConfig 读取容器内主配置内容（宿主机映射可读优先，否则 exec cat 兜底）。
func readMainConfig(target *Target, spec servicemgrdata.ConfigFile) (string, bool) {
	if strings.Compare(spec.HostPath, ``) != 0 && spec.Available {
		// #nosec G304 -- 路径来自服务清单主配置的宿主机映射
		if data, err := os.ReadFile(spec.HostPath); err == nil {
			return string(data), true
		}
	}
	out, code, err := servicemgr.Svc.ContainerExec(execRef(target), []string{`cat`, spec.Path})
	if err != nil || code != 0 {
		return ``, false
	}
	return out, true
}

// globResolveOne 解析带 * 通配的路径（命中首个匹配；无通配或不匹配原样返回）。
func globResolveOne(path string) string {
	if !strings.Contains(path, `*`) {
		return path
	}
	if matches, err := filepath.Glob(path); err == nil && len(matches) > 0 {
		return matches[0]
	}
	return path
}
