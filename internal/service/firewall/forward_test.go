package firewall

import (
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestSocatArgs socat 参数拼装：TCP/UDP 两种形态、网卡可选、目标缺省本机。
func TestSocatArgs(t *testing.T) {
	cases := []struct {
		name string
		spec SocatSpec
		want string
	}{
		{
			name: `TCP 本机`,
			spec: SocatSpec{Protocol: `tcp`, SrcPort: `22`, DstIP: ``, DstPort: `122`},
			want: `-d TCP-LISTEN:22,fork,reuseaddr TCP:127.0.0.1:122`,
		},
		{
			name: `TCP 指定网卡与远程目标`,
			spec: SocatSpec{Protocol: `tcp`, SrcPort: `8080`, DstIP: `10.0.0.2`, DstPort: `80`, InIface: `eth0`},
			want: `-d TCP-LISTEN:8080,fork,reuseaddr,bind=eth0 TCP:10.0.0.2:80`,
		},
		{
			name: `UDP 远程目标`,
			spec: SocatSpec{Protocol: `udp`, SrcPort: `5353`, DstIP: `8.8.8.8`, DstPort: `53`},
			want: `-d UDP-LISTEN:5353,fork,reuseaddr UDP:8.8.8.8:53`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(socatArgs(tc.spec), ` `)
			if strings.Compare(got, tc.want) != 0 {
				t.Fatalf("socatArgs() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestSystemdUnitContent unit 文件内容：ExecStart 含绝对路径 socat，备注剥离换行。
func TestSystemdUnitContent(t *testing.T) {
	m := &firewalldata.PortForwardRecord{
		Uuid: `uuid-1`, Protocol: `tcp`, SrcPort: `22`,
		DstIP: `10.0.0.2`, DstPort: `80`, Remark: "我的\n转发",
	}
	content := systemdUnitContent(`/usr/bin/socat`, m)
	if !strings.Contains(content, `ExecStart=/usr/bin/socat -d TCP-LISTEN:22,fork,reuseaddr TCP:10.0.0.2:80`) {
		t.Fatalf("unit 缺少正确的 ExecStart:\n%s", content)
	}
	if !strings.Contains(content, `Restart=always`) || !strings.Contains(content, `WantedBy=multi-user.target`) {
		t.Fatalf("unit 缺少自愈/开机恢复配置:\n%s", content)
	}
	if strings.Contains(content, "我的\n转发") {
		t.Fatal("备注中的换行必须被剥离线，防止写坏 unit 结构")
	}
}

// TestDstIsLocal 目标是否本机的判定（空 / 回环 / 网卡 IP）。
func TestDstIsLocal(t *testing.T) {
	cases := map[string]bool{
		``:            true,
		`127.0.0.1`:   true,
		`::1`:         true,
		`localhost`:   true,
		`10.0.0.2`:    false,
		`example.com`: false,
	}
	for dst, want := range cases {
		if got := dstIsLocal(dst); got != want {
			t.Errorf("dstIsLocal(%q) = %v, want %v", dst, got, want)
		}
	}
}

// TestValidateForwardOption 入参校验：协议/端口/地址/网卡。
func TestValidateForwardOption(t *testing.T) {
	valid := &firewalldata.PortForwardOption{Protocol: `tcp`, SrcPort: `22`, DstIP: `127.0.0.1`, DstPort: `122`}
	if err := validateForwardOption(valid); err != nil {
		t.Fatalf("合法入参应通过，实际 %v", err)
	}
	invalids := []*firewalldata.PortForwardOption{
		{Protocol: `icmp`, SrcPort: `22`, DstPort: `122`},                         // 协议不支持
		{Protocol: `tcp`, SrcPort: `80-90`, DstPort: `122`},                       // 源端口是范围
		{Protocol: `tcp`, SrcPort: `22`, DstPort: `70000`},                        // 目标端口越界
		{Protocol: `tcp`, SrcPort: `22`, DstIP: `10.0.0.0/24`, DstPort: `1`},      // 地址是 CIDR
		{Protocol: `tcp`, SrcPort: `22`, DstIP: ``, InIface: `a b`, DstPort: `1`}, // 网卡名含空格
	}
	for _, opt := range invalids {
		if err := validateForwardOption(opt); err == nil {
			t.Fatalf("非法入参应被拒绝: %+v", opt)
		}
	}
}

// TestPrecheckForwardSelfLoop 本机自环预检：目标本机且源=目的，拒绝。
func TestPrecheckForwardSelfLoop(t *testing.T) {
	svc := newForwardTestService(t)
	m := &firewalldata.PortForwardRecord{
		Protocol: `tcp`, SrcPort: `122`, DstIP: ``, DstPort: `122`,
	}
	if err := svc.precheckForward(m); err == nil {
		t.Fatal(`源=目的且目标本机应被拒绝（自环）`)
	}
}

// TestPrecheckForwardDuplicate 重复规则预检：同协议同源端口只允许一条。
func TestPrecheckForwardDuplicate(t *testing.T) {
	svc := newForwardTestService(t)
	if err := svc.repoLocked().Create(&firewalldata.PortForwardRecord{
		Protocol: `tcp`, SrcPort: `2200`, DstIP: ``, DstPort: `22`, Enabled: false,
	}); err != nil {
		t.Fatalf("预置规则失败: %v", err)
	}
	m := &firewalldata.PortForwardRecord{Protocol: `tcp`, SrcPort: `2200`, DstIP: ``, DstPort: `23`}
	if err := svc.precheckForward(m); err == nil {
		t.Fatal(`同协议同源端口已存在规则，应被拒绝`)
	}
	// 不同协议不冲突
	other := &firewalldata.PortForwardRecord{Protocol: `udp`, SrcPort: `2200`, DstIP: ``, DstPort: `23`}
	if err := svc.precheckForward(other); err != nil {
		t.Fatalf(`udp 同端口不应与 tcp 冲突: %v`, err)
	}
}

// TestSocatForwardLive 端到端：起 socat 转发到本地 HTTP 服务，验证代理可达，
// 再停止并确认源端口被释放。缺 socat 或非 Linux 时跳过（CI 常无 socat）。
func TestSocatForwardLive(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("socat 进程生命周期用例仅在 Linux 运行，%s 平台跳过", runtime.GOOS)
	}
	svc := &ForwardService{}
	if _, err := svc.socatPath(); err != nil {
		t.Skipf("本机无 socat，跳过 live 用例: %v", err)
	}
	// 目标：一个只回固定串的本地 HTTP 服务
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`pong`))
	}))
	t.Cleanup(target.Close)
	// 取目标端口
	addr := strings.TrimPrefix(target.URL, `http://`)
	idx := strings.LastIndex(addr, `:`)
	dstIP, dstPort := `127.0.0.1`, addr[idx+1:]

	record := &firewalldata.PortForwardRecord{
		Uuid: `live-test`, Protocol: `tcp`, SrcPort: freeLocalPort(t),
		DstIP: dstIP, DstPort: dstPort, PersistMode: firewalldata.PersistPanel, Enabled: true,
	}
	pid, err := svc.startSocat(record)
	if err != nil {
		t.Fatalf("启动 socat 失败: %v", err)
	}
	if pid <= 0 || !socatAlive(pid) {
		t.Fatalf("socat 应已启动并存活，pid=%d", pid)
	}
	t.Cleanup(func() { _ = svc.stopSocat(pid) })

	// 经源端口访问应拿到目标服务的响应
	resp, err := http.Get(`http://127.0.0.1:` + record.SrcPort)
	if err != nil {
		t.Fatalf("经源端口访问失败: %v", err)
	}
	body := make([]byte, 4)
	_, _ = resp.Body.Read(body)
	_ = resp.Body.Close()
	if strings.Compare(string(body), `pong`) != 0 {
		t.Fatalf("转发内容不符，实际 %q", string(body))
	}

	// 停止后源端口必须释放（这是「源端口不能被搞挂」的直接验证）
	if err := svc.stopSocat(pid); err != nil {
		t.Fatalf("停止 socat 失败: %v", err)
	}
	if socatAlive(pid) {
		t.Fatal("停止后 socat 仍存活")
	}
	if _, err := http.Get(`http://127.0.0.1:` + record.SrcPort); err == nil {
		t.Fatal("停止后源端口应拒绝连接")
	}
}

// newForwardTestService 构造连好内存库的服务（预检用例用）。
func newForwardTestService(t *testing.T) *ForwardService {
	t.Helper()
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), `forward.db`))
	db, err := store.Open(config.DB{Type: `sqlite`, Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return &ForwardService{}
}

// freeLocalPort 取一个本机临时空闲端口（监听即关，给 live 用例用）。
func freeLocalPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Skipf("无法分配临时端口，跳过 live 用例: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return strconv.Itoa(port)
}
