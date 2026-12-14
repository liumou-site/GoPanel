// remote_engine_tls_test.go 远程引擎 TLS / mTLS 配置校验。
package container

import (
	"os"
	"path/filepath"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

func TestValidateRemoteEngineTLS(t *testing.T) {
	dir := t.TempDir()
	ca := filepath.Join(dir, `ca.pem`)
	cert := filepath.Join(dir, `cert.pem`)
	key := filepath.Join(dir, `key.pem`)
	for _, file := range []string{ca, cert, key} {
		if err := os.WriteFile(file, []byte(`pem`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := settingsdata.RemoteEngine{Label: `机房`, Kind: `docker`, Endpoint: `tcp://10.0.0.2:2376`}

	// 无 TLS：保持 nil。
	if _, err := ValidateRemoteEngine(base); err != nil {
		t.Fatalf("无 TLS 不应报错: %v", err)
	}

	// 标准 TLS + mTLS：合法。
	withTLS := base
	withTLS.TLS = &settingsdata.RemoteEngineTLS{
		Enabled: true, CAFile: ca, CertFile: cert, KeyFile: key, ServerName: `docker.example.com`,
	}
	engine, err := ValidateRemoteEngine(withTLS)
	if err != nil || engine.TLS == nil || !engine.TLS.Enabled {
		t.Fatalf("合法 TLS 配置不应报错: %v %#v", err, engine)
	}

	// 启用 TLS 但没有 CA 且不跳过校验：拒绝。
	noCA := base
	noCA.TLS = &settingsdata.RemoteEngineTLS{Enabled: true}
	if _, err := ValidateRemoteEngine(noCA); err == nil {
		t.Error("缺少 CA 且未跳过校验应被拒绝")
	}

	// 只有证书没有私钥：拒绝。
	halfMTLS := base
	halfMTLS.TLS = &settingsdata.RemoteEngineTLS{Enabled: true, CAFile: ca, CertFile: cert}
	if _, err := ValidateRemoteEngine(halfMTLS); err == nil {
		t.Error("mTLS 证书与私钥缺一应被拒绝")
	}

	// 相对路径：拒绝。
	relative := base
	relative.TLS = &settingsdata.RemoteEngineTLS{Enabled: true, CAFile: `ca.pem`}
	if _, err := ValidateRemoteEngine(relative); err == nil {
		t.Error("证书相对路径应被拒绝")
	}

	// 显式跳过校验且无 CA：允许（排障场景）。
	insecure := base
	insecure.TLS = &settingsdata.RemoteEngineTLS{Enabled: true, InsecureSkipVerify: true}
	if _, err := ValidateRemoteEngine(insecure); err != nil {
		t.Errorf("显式跳过校验时允许无 CA: %v", err)
	}
}
