package virus

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
)

// fakeClamd 一个最小的 clamd 协议服务端：PING / VERSION / INSTREAM / RELOAD。
// 只实现被测代码用到的分支，够验证「分块推送 + 应答解析 + 命中判定」。
type fakeClamd struct {
	listener net.Listener
	infected []byte // 内容包含该字节串时判定为命中
}

func newFakeClamd(t *testing.T, infected string) *fakeClamd {
	t.Helper()
	ln, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf(`监听失败: %v`, err)
	}
	f := &fakeClamd{listener: ln, infected: []byte(infected)}
	go f.serve()
	t.Cleanup(func() { _ = ln.Close() })
	return f
}

func (f *fakeClamd) addr() string { return f.listener.Addr().String() }

func (f *fakeClamd) serve() {
	for {
		conn, err := f.listener.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeClamd) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	cmd, err := readCommand(conn)
	if err != nil {
		return
	}
	switch cmd {
	case `PING`:
		_, _ = conn.Write([]byte("PONG\x00"))
	case `VERSION`:
		_, _ = conn.Write([]byte("ClamAV 1.4.3/27654/Wed Dec 10 07:22:31 2025\x00"))
	case `RELOAD`:
		_, _ = conn.Write([]byte("RELOADING\x00"))
	case `INSTREAM`:
		body, err := readStream(conn)
		if err != nil {
			return
		}
		if bytes.Contains(body, f.infected) {
			_, _ = conn.Write([]byte("stream: Win.Test.EICAR_HDB-1 FOUND\x00"))
			return
		}
		_, _ = conn.Write([]byte("stream: OK\x00"))
	default:
		_, _ = conn.Write([]byte("UNKNOWN COMMAND\x00"))
	}
}

// readCommand 读到 \0 为止，去掉 z 前缀。
func readCommand(r io.Reader) (string, error) {
	var buf []byte
	one := make([]byte, 1)
	for {
		if _, err := r.Read(one); err != nil {
			return ``, err
		}
		if one[0] == 0 {
			break
		}
		buf = append(buf, one[0])
	}
	return strings.TrimPrefix(string(buf), `z`), nil
}

// readStream 按 4 字节大端长度读分块，长度为 0 结束。
func readStream(r io.Reader) ([]byte, error) {
	var out []byte
	for {
		var size [4]byte
		if _, err := io.ReadFull(r, size[:]); err != nil {
			return nil, err
		}
		n := binary.BigEndian.Uint32(size[:])
		if n == 0 {
			return out, nil
		}
		chunk := make([]byte, n)
		if _, err := io.ReadFull(r, chunk); err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
}

func TestClientPingVersionReload(t *testing.T) {
	server := newFakeClamd(t, `EICAR`)
	client, err := NewClient(server.addr(), 5*time.Second)
	if err != nil {
		t.Fatalf(`创建客户端: %v`, err)
	}
	ctx := context.Background()
	if err = client.Ping(ctx); err != nil {
		t.Fatalf(`PING 失败: %v`, err)
	}
	version, err := client.Version(ctx)
	if err != nil {
		t.Fatalf(`VERSION 失败: %v`, err)
	}
	engine, sigVersion, sigDate, age := parseSignatureInfo(version)
	if engine != `1.4.3` || sigVersion != `27654` || !strings.Contains(sigDate, `Dec 10`) {
		t.Fatalf(`版本解析不符: engine=%q sig=%q date=%q`, engine, sigVersion, sigDate)
	}
	if age < 0 {
		t.Fatalf(`病毒库日期应可解析出天数，实际 %d`, age)
	}
	if err = client.Reload(ctx); err != nil {
		t.Fatalf(`RELOAD 失败: %v`, err)
	}
}

func TestScanFileDetectsAndPasses(t *testing.T) {
	server := newFakeClamd(t, `EICAR`)
	client, err := NewClient(`tcp://`+server.addr(), 5*time.Second)
	if err != nil {
		t.Fatalf(`创建客户端: %v`, err)
	}
	dir := t.TempDir()
	clean := filepath.Join(dir, `clean.txt`)
	if err = os.WriteFile(clean, []byte(`hello world`), 0o600); err != nil {
		t.Fatalf(`写测试文件: %v`, err)
	}
	res, err := client.ScanFile(context.Background(), clean, 11)
	if err != nil {
		t.Fatalf(`扫描干净文件失败: %v`, err)
	}
	if res.Infected || res.Signature != `` {
		t.Fatalf(`干净文件不应命中: %+v`, res)
	}
	bad := filepath.Join(dir, `bad.bin`)
	if err = os.WriteFile(bad, []byte(`X5O!P%@AP-EICAR-TEST`), 0o600); err != nil {
		t.Fatalf(`写测试文件: %v`, err)
	}
	res, err = client.ScanFile(context.Background(), bad, 22)
	if err != nil {
		t.Fatalf(`扫描命中文件失败: %v`, err)
	}
	if !res.Infected || res.Signature != `Win.Test.EICAR_HDB-1` {
		t.Fatalf(`命中解析不符: %+v`, res)
	}
}

func TestParseScanResponse(t *testing.T) {
	cases := []struct {
		raw       string
		infected  bool
		signature string
		expectErr bool
	}{
		{raw: `stream: OK`},
		{raw: `stream: Win.Trojan.Agent-123 FOUND`, infected: true, signature: `Win.Trojan.Agent-123`},
		{raw: `stream: Unix.Malware.Agent FOUND`, infected: true, signature: `Unix.Malware.Agent`},
		{raw: `INSTREAM size limit exceeded. ERROR`, expectErr: true},
	}
	for _, tc := range cases {
		res, err := parseScanResponse(tc.raw)
		if tc.expectErr {
			if err == nil {
				t.Fatalf(`%q 应返回错误`, tc.raw)
			}
			continue
		}
		if err != nil {
			t.Fatalf(`%q 解析失败: %v`, tc.raw, err)
		}
		if res.Infected != tc.infected || res.Signature != tc.signature {
			t.Fatalf(`%q 解析不符: %+v`, tc.raw, res)
		}
	}
}

func TestNormalizeSetting(t *testing.T) {
	m := &virusdata.Setting{
		Enabled: `yes`, UploadScan: ``, Quarantine: `ON`,
		OversizePolicy: `whatever`, MaxFileMB: 0, Concurrency: 99, ScanTime: `25:61`,
	}
	normalizeSetting(m)
	if m.Enabled != virusdata.FlagOff || m.UploadScan != virusdata.FlagOff || m.Quarantine != virusdata.FlagOff {
		t.Fatalf(`开关应收敛为 on/off: %+v`, m)
	}
	if m.OversizePolicy != virusdata.OversizeSkip {
		t.Fatalf(`超限策略应收敛为 skip: %q`, m.OversizePolicy)
	}
	if m.MaxFileMB != defaultMaxMB || m.Concurrency != defaultConc {
		t.Fatalf(`数值应回退默认值: %+v`, m)
	}
	if m.ScanTime != `03:30` {
		t.Fatalf(`非法时间应回退默认值: %q`, m.ScanTime)
	}
}

func TestParseVarsAndPort(t *testing.T) {
	vars := parseVars("CLAMD_PORT=3311\nSTORE_APP_IDENT=clamav\n\nBROKEN\n")
	if vars[`CLAMD_PORT`] != `3311` || vars[`STORE_APP_IDENT`] != `clamav` {
		t.Fatalf(`变量解析不符: %+v`, vars)
	}
	if port := clamdPort(vars); port != `3311` {
		t.Fatalf(`端口解析不符: %q`, port)
	}
	if port := clamdPort(map[string]string{`CLAMD_PORT`: `abc`}); port != DefaultClamdPort {
		t.Fatalf(`非法端口应回退默认: %q`, port)
	}
}

func TestValidateScanPath(t *testing.T) {
	if _, err := validateScanPath(`relative/path`); err == nil {
		t.Fatalf(`相对路径应被拒绝`)
	}
	if _, err := validateScanPath(`/proc`); err == nil {
		t.Fatalf(`/proc 应被拒绝`)
	}
	dir := t.TempDir()
	got, err := validateScanPath(dir)
	if err != nil || got != dir {
		t.Fatalf(`合法目录应通过: %q %v`, got, err)
	}
}
