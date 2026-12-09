package upgrade

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 上传路径的摘要校验：在线下载能顺手取同级的 SHA256SUMS，上传取不到，
// 因此摘要由调用方显式提供 —— 这条路径此前完全没有一重校验（ISSUE #257）。

// TestVerifyUploadChecksum 覆盖「提供 / 不提供 / 对不上 / 只给一行」四种输入
func TestVerifyUploadChecksum(t *testing.T) {
	const asset = `GoPanel-linux-amd64.tar.gz`
	actual := strings.Repeat(`ab`, 32)

	// 未提供摘要 → 未比对，且不算失败（由调用方回显摘要并提示）
	verified, err := verifyUploadChecksum(UploadChecksum{}, asset, actual)
	if err != nil || verified {
		t.Fatalf("未提供摘要应「未比对且不报错」: verified=%v err=%v", verified, err)
	}
	// 只给一行「摘要 + 文件名」也能比对
	verified, err = verifyUploadChecksum(UploadChecksum{Sums: actual + "  " + asset}, asset, actual)
	if err != nil || !verified {
		t.Fatalf("单行摘要应比对通过: verified=%v err=%v", verified, err)
	}
	// 对不上 → 拒绝
	if _, err := verifyUploadChecksum(UploadChecksum{Sums: strings.Repeat(`cd`, 32) + "  " + asset}, asset, actual); err == nil {
		t.Fatal("清单一行的摘要对不上应拒绝")
	}
	// 摘要里没有本附件条目 → 拒绝（不能当作「无需校验」）
	if _, err := verifyUploadChecksum(UploadChecksum{Sums: actual + "  GoPanel-linux-arm64.tar.gz"}, asset, actual); err == nil {
		t.Fatal("摘要缺本附件条目应拒绝")
	}
	// AssetName 可显式指定（用户上传的文件名与摘要里的名字不一致时）
	verified, err = verifyUploadChecksum(
		UploadChecksum{Sums: actual + "  " + asset, AssetName: asset},
		`renamed.tar.gz`, actual,
	)
	if err != nil || !verified {
		t.Fatalf("显式指定条目名应比对通过: verified=%v err=%v", verified, err)
	}
}

// TestSaveUploadWithChecksum 上传压缩包：摘要匹配则落盘，不匹配则拒绝且不落盘
func TestSaveUploadWithChecksum(t *testing.T) {
	dir := t.TempDir()
	// 程序路径钩子决定 pendingFilePath（待替换文件与程序同目录）；
	// method() 会 Stat 程序路径，故须让这个文件真实存在，否则判为 manual 部署
	target := filepath.Join(dir, `gopanel`)
	if err := os.WriteFile(target, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	executablePathHook = func() string { return target }
	t.Cleanup(func() { executablePathHook = nil })

	elf := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0x41}, minBinarySize)...)
	asset := `GoPanel-linux-amd64.tar.gz`
	pkg := makePackage(t, `GoPanel-linux-amd64`, elf)
	sum := sha256.Sum256(pkg)
	actual := hex.EncodeToString(sum[:])

	svc := newUploadService(t)

	// 摘要匹配 → 落盘为解压后的裸二进制
	result, err := svc.SaveUpload(bytes.NewReader(pkg), asset, UploadChecksum{Sums: actual + "  " + asset})
	if err != nil {
		t.Fatalf("摘要匹配应上传成功: %v", err)
	}
	if strings.Compare(result.SHA256, sha256File(pendingFilePath())) != 0 {
		t.Fatal("SHA256 应为落盘裸二进制的摘要")
	}
	if got, _ := os.ReadFile(pendingFilePath()); !bytes.Equal(got, elf) {
		t.Fatal("落盘内容应为解压后的裸 ELF")
	}
	_ = os.Remove(pendingFilePath())

	// 摘要不匹配 → 拒绝，且不落盘
	_, err = svc.SaveUpload(bytes.NewReader(pkg), asset, UploadChecksum{Sums: strings.Repeat(`cd`, 32) + "  " + asset})
	if err == nil || !strings.Contains(err.Error(), `不匹配`) {
		t.Fatalf("摘要不匹配应拒绝: %v", err)
	}
	if _, statErr := os.Stat(pendingFilePath()); !os.IsNotExist(statErr) {
		t.Fatal("拒绝时不应落盘")
	}

	// 未提供摘要 → 放行（可用性出口），但必须已校验包内 ELF
	if _, err = svc.SaveUpload(bytes.NewReader(pkg), asset, UploadChecksum{}); err != nil {
		t.Fatalf("未提供摘要应放行由包内校验兜底: %v", err)
	}
	_ = os.Remove(pendingFilePath())
}

// TestResolveAssetName 上传文件名为空 / 为「.」时按本机平台推断附件名
func TestResolveAssetName(t *testing.T) {
	if got := resolveAssetName(`GoPanel-linux-amd64.tar.gz`, `linux`, `amd64`); strings.Compare(got, `GoPanel-linux-amd64.tar.gz`) != 0 {
		t.Fatalf("应保留上传文件名, got %q", got)
	}
	want := AssetName(`linux`, `amd64`)
	for _, in := range []string{``, `   `, `.`} {
		if got := resolveAssetName(in, `linux`, `amd64`); strings.Compare(got, want) != 0 {
			t.Fatalf("resolveAssetName(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

// TestUploadMessage 文案必须区分「比对过」与「没比对」，不能让用户误以为已校验
func TestUploadMessage(t *testing.T) {
	if got := uploadMessage(2048, true); !strings.Contains(got, `摘要校验`) {
		t.Fatalf("已校验的文案应点明摘要校验, got %q", got)
	}
	if got := uploadMessage(2048, false); !strings.Contains(got, `未提供摘要`) {
		t.Fatalf("未校验的文案应明示未提供摘要, got %q", got)
	}
}

// newUploadService 构造一个「Linux 二进制部署」的服务实例。
// 先跑 init（它会把 cfg 覆盖成环境推导值），再钉住配置，避免测试受宿主环境影响。
func newUploadService(t *testing.T) *Service {
	t.Helper()
	svc := &Service{}
	svc.init()
	svc.cfg = Config{GOOS: `linux`, GOARCH: `amd64`}
	return svc
}
