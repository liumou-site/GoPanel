// container_create_test.go 创建容器的入参校验与 Docker 配置组装单测
// （纯函数不触 Docker）。
package container

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/network"
)

func TestValidateContainerCreateInput(t *testing.T) {
	base := func() *ContainerCreateInput {
		return &ContainerCreateInput{Name: `web`, Image: `nginx:stable-alpine`}
	}
	cases := []struct {
		name   string
		mutate func(in *ContainerCreateInput)
		wantOK bool
	}{
		{name: `最小入参`, mutate: func(in *ContainerCreateInput) {}, wantOK: true},
		{name: `空名称`, mutate: func(in *ContainerCreateInput) { in.Name = `  ` }},
		{name: `非法名称字符`, mutate: func(in *ContainerCreateInput) { in.Name = `web stack` }},
		{name: `符号开头名称`, mutate: func(in *ContainerCreateInput) { in.Name = `-web` }},
		{name: `空镜像`, mutate: func(in *ContainerCreateInput) { in.Image = ` ` }},
		{name: `空重启策略默认 no`, mutate: func(in *ContainerCreateInput) { in.Restart = `` }, wantOK: true},
		{name: `非法重启策略`, mutate: func(in *ContainerCreateInput) { in.Restart = `sometimes` }},
		{name: `容器端口必填`, mutate: func(in *ContainerCreateInput) {
			in.Ports = []ContainerCreatePort{{HostPort: `8080`, ContainerPort: ` `}}
		}},
		{name: `容器端口越界`, mutate: func(in *ContainerCreateInput) {
			in.Ports = []ContainerCreatePort{{ContainerPort: `70000`}}
		}},
		{name: `宿主端口非数字`, mutate: func(in *ContainerCreateInput) {
			in.Ports = []ContainerCreatePort{{HostPort: `8a80`, ContainerPort: `80`}}
		}},
		{name: `合法端口映射`, mutate: func(in *ContainerCreateInput) {
			in.Ports = []ContainerCreatePort{{HostPort: `8080`, ContainerPort: `80`, Protocol: `UDP`}}
		}, wantOK: true},
		{name: `挂载路径缺失`, mutate: func(in *ContainerCreateInput) {
			in.Mounts = []ContainerCreateMount{{HostPath: `/srv`, ContainerPath: ``}}
		}},
		{name: `挂载权限非法`, mutate: func(in *ContainerCreateInput) {
			in.Mounts = []ContainerCreateMount{{HostPath: `/srv`, ContainerPath: `/x`, Mode: `ro+w`}}
		}},
		{name: `额外 hosts 缺 IP`, mutate: func(in *ContainerCreateInput) {
			in.ExtraHosts = []ContainerCreateKV{{Key: `a.com`}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := base()
			tc.mutate(in)
			err := validateContainerCreateInput(in)
			if tc.wantOK && err != nil {
				t.Fatalf("期望通过，实际失败: %v", err)
			}
			if !tc.wantOK && err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
		})
	}
}

// TestNormalizeContainerCreateInput 归一化：协议默认 tcp、空 Key 行被丢弃。
func TestNormalizeContainerCreateInput(t *testing.T) {
	in := &ContainerCreateInput{
		Name:       ` web `,
		Image:      ` nginx `,
		Ports:      []ContainerCreatePort{{ContainerPort: `80`}},
		Env:        []ContainerCreateKV{{Key: `  TZ `, Value: ` Asia/Shanghai `}, {Key: `  `}},
		Labels:     []ContainerCreateKV{{Key: `keep`}},
		ExtraHosts: []ContainerCreateKV{{Key: ` a.com `, Value: `1.2.3.4`}, {}},
	}
	if err := validateContainerCreateInput(in); err != nil {
		t.Fatalf("归一化后校验失败: %v", err)
	}
	if strings.Compare(in.Name, `web`) != 0 || strings.Compare(in.Image, `nginx`) != 0 {
		t.Fatalf("名称/镜像未去空白: %q %q", in.Name, in.Image)
	}
	if strings.Compare(in.Restart, `no`) != 0 {
		t.Fatalf("空重启策略应默认 no: %q", in.Restart)
	}
	if len(in.Ports) != 1 || strings.Compare(in.Ports[0].Protocol, `tcp`) != 0 {
		t.Fatalf("协议应默认 tcp: %+v", in.Ports)
	}
	if len(in.Env) != 1 || strings.Compare(in.Env[0].Key, `TZ`) != 0 || strings.Compare(in.Env[0].Value, `Asia/Shanghai`) != 0 {
		t.Fatalf("环境变量应去空白并丢弃空行: %+v", in.Env)
	}
	if len(in.Labels) != 1 || len(in.ExtraHosts) != 1 {
		t.Fatalf("空 Key 行应被丢弃: %+v %+v", in.Labels, in.ExtraHosts)
	}
}

func TestBuildContainerSpec(t *testing.T) {
	in := &ContainerCreateInput{
		Name: `web`, Image: `nginx:1`,
		Ports: []ContainerCreatePort{
			{HostPort: `8080`, ContainerPort: `80`},
			{HostIP: `127.0.0.1`, HostPort: `5353`, ContainerPort: `53`, Protocol: `udp`},
		},
		Mounts: []ContainerCreateMount{
			{HostPath: `/srv/site`, ContainerPath: `/usr/share/nginx/html`, Mode: `ro`},
			{HostPath: `dbdata`, ContainerPath: `/var/lib/data`},
		},
		Env:     []ContainerCreateKV{{Key: `TZ`, Value: `Asia/Shanghai`}},
		Labels:  []ContainerCreateKV{{Key: `app`, Value: `web`}},
		Network: `app-net`, Aliases: []string{`web`, ` `}, Hostname: `web-host`,
		ExtraHosts: []ContainerCreateKV{{Key: `db.local`, Value: `10.0.0.9`}},
		Cmd:        []string{`nginx`, `-g`, `daemon off;`},
		WorkingDir: `/work`, User: `1000:1000`,
		TTY: true, OpenStdin: true,
		Privileged: true, AutoRemove: true, PublishAll: true,
		CPUShares: 512, NanoCPUs: 1.5, MemoryMB: 512,
		Restart: `unless-stopped`,
	}
	if err := validateContainerCreateInput(in); err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	config, hostConf, netConf, err := buildContainerSpec(in, in.Network, netip.Addr{})
	if err != nil {
		t.Fatalf("组装配置失败: %v", err)
	}
	if strings.Compare(config.Image, `nginx:1`) != 0 || strings.Compare(config.Hostname, `web-host`) != 0 ||
		strings.Compare(config.WorkingDir, `/work`) != 0 || strings.Compare(config.User, `1000:1000`) != 0 {
		t.Fatalf("Config 基础字段不符: %+v", config)
	}
	if !config.Tty || !config.OpenStdin {
		t.Fatalf("TTY / OpenStdin 未生效: %+v", config)
	}
	if len(config.Env) != 1 || strings.Compare(config.Env[0], `TZ=Asia/Shanghai`) != 0 {
		t.Fatalf("环境变量不符: %v", config.Env)
	}
	if strings.Compare(config.Labels[`app`], `web`) != 0 {
		t.Fatalf("标签不符: %v", config.Labels)
	}
	if len(config.Cmd) != 3 || strings.Compare(config.Cmd[2], `daemon off;`) != 0 {
		t.Fatalf("命令不符: %v", config.Cmd)
	}
	// 端口：两条映射都应进入 PortBindings 并声明 ExposedPorts
	tcp, _ := network.ParsePort(`80/tcp`)
	udp, _ := network.ParsePort(`53/udp`)
	if binds := hostConf.PortBindings[tcp]; len(binds) != 1 || strings.Compare(binds[0].HostPort, `8080`) != 0 {
		t.Fatalf("80/tcp 绑定不符: %v", hostConf.PortBindings[tcp])
	}
	if binds := hostConf.PortBindings[udp]; len(binds) != 1 || strings.Compare(binds[0].HostPort, `5353`) != 0 {
		t.Fatalf("53/udp 绑定不符: %v", hostConf.PortBindings[udp])
	}
	if _, ok := config.ExposedPorts[tcp]; !ok {
		t.Fatalf("80/tcp 应声明为 ExposedPorts: %v", config.ExposedPorts)
	}
	// 挂载：bind 语法保序
	wantBinds := []string{`/srv/site:/usr/share/nginx/html:ro`, `dbdata:/var/lib/data`}
	if len(hostConf.Binds) != 2 || strings.Compare(strings.Join(hostConf.Binds, `,`), strings.Join(wantBinds, `,`)) != 0 {
		t.Fatalf("挂载 Binds 不符: %v", hostConf.Binds)
	}
	// 网络：NetworkMode + EndpointsConfig 别名（空别名被过滤）
	if strings.Compare(string(hostConf.NetworkMode), `app-net`) != 0 {
		t.Fatalf("NetworkMode 不符: %q", hostConf.NetworkMode)
	}
	if netConf == nil || netConf.EndpointsConfig[`app-net`] == nil {
		t.Fatalf("EndpointsConfig 缺失")
	} else if aliases := netConf.EndpointsConfig[`app-net`].Aliases; len(aliases) != 1 || strings.Compare(aliases[0], `web`) != 0 {
		t.Fatalf("别名过滤空串失败: %v", aliases)
	}
	// 额外 hosts / 资源 / 开关
	if len(hostConf.ExtraHosts) != 1 || strings.Compare(hostConf.ExtraHosts[0], `db.local:10.0.0.9`) != 0 {
		t.Fatalf("额外 hosts 不符: %v", hostConf.ExtraHosts)
	}
	if hostConf.CPUShares != 512 || hostConf.NanoCPUs != 1_500_000_000 ||
		hostConf.Memory != 512*1024*1024 {
		t.Fatalf("资源配置不符: shares=%d cpus=%d mem=%d", hostConf.CPUShares, hostConf.NanoCPUs, hostConf.Memory)
	}
	if !hostConf.Privileged || !hostConf.AutoRemove || !hostConf.PublishAllPorts {
		t.Fatalf("privileged / autoRemove / publishAll 未生效: %+v", hostConf)
	}
	if strings.Compare(string(hostConf.RestartPolicy.Name), `unless-stopped`) != 0 {
		t.Fatalf("重启策略不符: %q", hostConf.RestartPolicy.Name)
	}
}

// TestBuildContainerSpecDefaults 最小入参：不设端口 / 网络 / 重启 / 资源时
// 对应字段保持零值（由 Docker 引擎取默认）。
func TestBuildContainerSpecDefaults(t *testing.T) {
	in := &ContainerCreateInput{Name: `web`, Image: `nginx:1`}
	if err := validateContainerCreateInput(in); err != nil {
		t.Fatalf("最小入参校验失败: %v", err)
	}
	config, hostConf, netConf, err := buildContainerSpec(in, in.Network, netip.Addr{})
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(hostConf.PortBindings) != 0 || len(hostConf.Binds) != 0 {
		t.Fatalf("无端口/挂载时不应产生绑定: %+v", hostConf)
	}
	if strings.Compare(string(hostConf.NetworkMode), ``) != 0 || netConf != nil {
		t.Fatalf("未指定网络时不应设置 NetworkMode / EndpointsConfig: %+v %v", hostConf.NetworkMode, netConf)
	}
	if strings.Compare(string(hostConf.RestartPolicy.Name), ``) != 0 {
		t.Fatalf("no 策略不应设置 RestartPolicy: %q", hostConf.RestartPolicy.Name)
	}
	if hostConf.NanoCPUs != 0 || hostConf.Memory != 0 {
		t.Fatalf("未指定资源时不应设限: %+v", hostConf.Resources)
	}
	if strings.Compare(config.Image, `nginx:1`) != 0 {
		t.Fatalf("镜像不符: %q", config.Image)
	}
}

// TestBuildContainerSpecStaticIP 自定义网络 + 固定 IP：地址写入端点 IPAMConfig，
// 未指定地址时 IPAMConfig 保持为空（交给 IPAM 动态分配）。
func TestBuildContainerSpecStaticIP(t *testing.T) {
	addr := netip.MustParseAddr(`172.20.0.9`)
	in := &ContainerCreateInput{
		Name: `web`, Image: `nginx:1`,
		Network: `app-net`, StaticIP: `172.20.0.9`, Aliases: []string{`web`},
	}
	if err := validateContainerCreateInput(in); err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	_, hostConf, netConf, err := buildContainerSpec(in, in.Network, addr)
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if strings.Compare(string(hostConf.NetworkMode), `app-net`) != 0 {
		t.Fatalf("NetworkMode 不符: %q", hostConf.NetworkMode)
	}
	ep := netConf.EndpointsConfig[`app-net`]
	if ep == nil || ep.IPAMConfig == nil || ep.IPAMConfig.IPv4Address != addr {
		t.Fatalf("固定 IP 未写入 IPAMConfig: %+v", ep)
	}
	// 不指定固定 IP：IPAMConfig 应为空
	_, _, netConf2, err := buildContainerSpec(in, in.Network, netip.Addr{})
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if ep2 := netConf2.EndpointsConfig[`app-net`]; ep2.IPAMConfig != nil {
		t.Fatalf("未指定固定 IP 时不应有 IPAMConfig: %+v", ep2.IPAMConfig)
	}
}
