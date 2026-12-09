// containers_create_args.go 把 Docker 创建参数翻译为 nerdctl create 命令行。
package nerdctlapi

import (
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// buildCreateArgs 按 Docker 创建页字段生成 nerdctl create 参数。
func buildCreateArgs(body *container.CreateRequest, name string) []string {
	args := []string{`create`}
	if strings.Compare(name, ``) != 0 {
		args = append(args, `--name`, name)
	}
	args = appendConfigArgs(args, body.Config)
	if body.HostConfig != nil {
		args = appendHostConfigArgs(args, body.HostConfig)
	}
	args = append(args, body.Image)
	return append(args, body.Cmd...)
}

// appendConfigArgs 追加容器基础配置参数。
func appendConfigArgs(args []string, cfg *container.Config) []string {
	for _, env := range cfg.Env {
		args = append(args, `-e`, env)
	}
	for k, v := range cfg.Labels {
		args = append(args, `--label`, k+`=`+v)
	}
	if strings.Compare(cfg.Hostname, ``) != 0 {
		args = append(args, `-h`, cfg.Hostname)
	}
	if strings.Compare(cfg.User, ``) != 0 {
		args = append(args, `-u`, cfg.User)
	}
	if strings.Compare(cfg.WorkingDir, ``) != 0 {
		args = append(args, `-w`, cfg.WorkingDir)
	}
	if cfg.Tty {
		args = append(args, `-t`)
	}
	if cfg.OpenStdin {
		args = append(args, `-i`)
	}
	if len(cfg.Entrypoint) > 0 {
		args = append(args, `--entrypoint`, strings.Join(cfg.Entrypoint, ` `))
	}
	return args
}

// appendHostConfigArgs 追加挂载、端口、网络和资源限制参数。
func appendHostConfigArgs(args []string, hc *container.HostConfig) []string {
	for _, bind := range hc.Binds {
		args = append(args, `-v`, bind)
	}
	for _, m := range hc.Mounts {
		mountArg := `type=` + string(m.Type) + `,source=` + m.Source + `,target=` + m.Target
		if m.ReadOnly {
			mountArg += `,readonly`
		}
		args = append(args, `--mount`, mountArg)
	}
	args = appendPortArgs(args, hc.PortBindings)
	if strings.Compare(string(hc.RestartPolicy.Name), ``) != 0 {
		args = append(args, `--restart`, string(hc.RestartPolicy.Name))
	}
	if strings.Compare(string(hc.NetworkMode), ``) != 0 && strings.Compare(string(hc.NetworkMode), `default`) != 0 {
		args = append(args, `--network`, string(hc.NetworkMode))
	}
	if hc.Privileged {
		args = append(args, `--privileged`)
	}
	for _, c := range hc.CapAdd {
		args = append(args, `--cap-add`, c)
	}
	for _, c := range hc.CapDrop {
		args = append(args, `--cap-drop`, c)
	}
	if hc.ReadonlyRootfs {
		args = append(args, `--read-only`)
	}
	if hc.AutoRemove {
		args = append(args, `--rm`)
	}
	if strings.Compare(string(hc.PidMode), ``) != 0 {
		args = append(args, `--pid`, string(hc.PidMode))
	}
	if strings.Compare(string(hc.IpcMode), ``) != 0 {
		args = append(args, `--ipc`, string(hc.IpcMode))
	}
	return appendResourceArgs(args, hc)
}

// appendPortArgs 追加端口暴露与绑定参数。
func appendPortArgs(args []string, ports network.PortMap) []string {
	for port, bindings := range ports {
		if len(bindings) == 0 {
			args = append(args, `--expose`, port.Port()+`/`+string(port.Proto()))
			continue
		}
		for _, b := range bindings {
			host := b.HostPort
			if b.HostIP.IsValid() && strings.Compare(b.HostIP.String(), `0.0.0.0`) != 0 {
				host = b.HostIP.String() + `:` + host
			}
			if strings.Compare(host, ``) == 0 {
				args = append(args, `-p`, port.Port()+`/`+string(port.Proto()))
			} else {
				args = append(args, `-p`, host+`:`+port.Port()+`/`+string(port.Proto()))
			}
		}
	}
	return args
}

// appendResourceArgs 追加内存、CPU、DNS、hosts 和共享内存参数。
func appendResourceArgs(args []string, hc *container.HostConfig) []string {
	if hc.Memory > 0 {
		args = append(args, `-m`, strconv.FormatInt(hc.Memory, 10))
	}
	if hc.NanoCPUs > 0 {
		args = append(args, `--cpus`, strconv.FormatFloat(float64(hc.NanoCPUs)/1e9, 'f', -1, 64))
	}
	for _, d := range hc.DNS {
		args = append(args, `--dns`, d.String())
	}
	for _, h := range hc.ExtraHosts {
		args = append(args, `--add-host`, h)
	}
	if hc.ShmSize > 0 {
		args = append(args, `--shm-size`, strconv.FormatInt(hc.ShmSize, 10))
	}
	return args
}
