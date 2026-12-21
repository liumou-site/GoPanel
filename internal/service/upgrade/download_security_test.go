package upgrade

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEnsureDownloadableRequiresHTTPS(t *testing.T) {
	svc := &Service{}
	svc.cfg = Config{
		RepoSlug: `liumou178/GoPanel`, WebHost: `https://cnb.cool`, GOOS: `linux`, GOARCH: `amd64`,
	}
	if err := svc.ensureDownloadable(`http://cnb.cool/liumou178/GoPanel/-/releases/download/v1.0.0/GoPanel-linux-amd64.tar.gz`); err == nil {
		t.Fatal(`HTTP 下载地址应被拒绝（仅允许 HTTPS）`)
	}
}

func TestConfigureDownloadRedirects(t *testing.T) {
	client := &http.Client{}
	configureDownloadRedirects(client)
	origin := httptest.NewRequest(http.MethodGet, `https://cnb.cool/liumou178/GoPanel/-/releases/download/v1.0.0/GoPanel-linux-amd64.tar.gz`, nil)

	// 发布站点跳转到独立资源域名（如 asset.cnb.cool）应放行
	crossHost := httptest.NewRequest(http.MethodGet, `https://asset.cnb.cool/assets/t/2sZ148a8BA4lnvwRoHji4z4Tl6B`, nil)
	if err := client.CheckRedirect(crossHost, []*http.Request{origin}); err != nil {
		t.Fatalf(`跨主机 HTTPS 重定向应被允许: %v`, err)
	}

	// 非 HTTPS 仍拒绝
	backToHTTP := httptest.NewRequest(http.MethodGet, `http://asset.cnb.cool/assets/t/demo`, nil)
	if err := client.CheckRedirect(backToHTTP, []*http.Request{origin}); err == nil {
		t.Fatal(`重定向到非 HTTPS 地址应被拒绝`)
	}

	// 重定向次数仍受限
	via := []*http.Request{origin, origin, origin}
	if err := client.CheckRedirect(crossHost, via); err == nil {
		t.Fatal(`重定向次数过多应被拒绝`)
	}
}

func TestVerifyChecksumSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf(`生成测试密钥失败: %v`, err)
	}
	const asset = `GoPanel-linux-amd64.tar.gz`
	content := []byte(`signed-package`)
	sum := sha256.Sum256(content)
	actual := hex.EncodeToString(sum[:])
	sums := []byte(actual + "  " + asset + "\n")
	sig := ed25519.Sign(priv, sums)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, `/SHA256SUMS.sig`):
			_, _ = w.Write([]byte(hex.EncodeToString(sig)))
		case strings.HasSuffix(r.URL.Path, `/SHA256SUMS`):
			_, _ = w.Write(sums)
		default:
			_, _ = w.Write(content)
		}
	}))
	defer srv.Close()
	client := &http.Client{Timeout: 3 * time.Second}
	t.Setenv(upgradeSigningPublicKeyEnv, hex.EncodeToString(pub))
	verified, err := verifyAgainstChecksum(client, srv.URL+`/`+asset, asset, actual)
	if err != nil || !verified {
		t.Fatalf(`有效签名应校验通过: verified=%v err=%v`, verified, err)
	}
	// 没有签名文件时，在配置公钥的情况下必须 fail-closed
	noSig := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, `/SHA256SUMS`) {
			_, _ = w.Write(sums)
			return
		}
		http.NotFound(w, r)
	}))
	defer noSig.Close()
	if _, err := verifyAgainstChecksum(client, noSig.URL+`/`+asset, asset, actual); err == nil {
		t.Fatal(`配置发布公钥后缺少签名文件应拒绝`)
	}
}
