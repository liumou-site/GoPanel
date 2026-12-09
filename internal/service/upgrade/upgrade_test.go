package upgrade

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// 升级服务纯逻辑：版本比较、URL 提取版本、字节格式化、
// Git refs / Release API 响应解析，以及回滚交换。

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"1.0.0", "1.0.1", -1},
		{"1.1.0", "1.0.9", 1},
		{"2.0.0", "1.9.9", 1},
		{"v1.2.3", "1.2.2", 1},
		{"1.0", "1.0.0", 0},
		{"", "", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, 期望 %d", c.a, c.b, got, c.want)
		}
	}
}

func TestIsNewer(t *testing.T) {
	if !IsNewer("2.0.0", "1.0.0") {
		t.Fatal("2.0.0 应新于 1.0.0")
	}
	if IsNewer("1.0.0", "2.0.0") {
		t.Fatal("1.0.0 不应新于 2.0.0")
	}
	if IsNewer("1.0.0", "1.0.0") {
		t.Fatal("相同版本不应判为新版")
	}
}

func TestIsNewerRelease(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		// 同数值版本：正式版新于预发布（开发版切稳定通道的核心场景）
		{"1.3.0", "1.3.0-beta.1", true},
		{"1.3.0", "1.3.0-beta.2", true},
		{"v1.3.0", "1.3.0-rc.1", true},
		// 反向：稳定版用户在开发通道不应被预发布「降级」提示
		{"1.3.0-beta.1", "1.3.0", false},
		// 预发布迭代之间按后缀排序
		{"1.3.0-beta.2", "1.3.0-beta.1", true},
		{"1.3.0-beta.10", "1.3.0-beta.9", true},
		{"1.3.0-rc.1", "1.3.0-beta.2", true},
		// 数值不同回到常规比较
		{"1.4.0-beta.1", "1.3.0", true},
		{"1.2.9", "1.3.0-beta.1", false},
		{"1.3.0", "1.3.0", false},
		{"1.3.0-beta.1", "1.3.0-beta.1", false},
	}
	for _, c := range cases {
		if got := IsNewerRelease(c.candidate, c.current); got != c.want {
			t.Errorf("IsNewerRelease(%q, %q) = %v, 期望 %v", c.candidate, c.current, got, c.want)
		}
	}
}

func TestVersionFromURL(t *testing.T) {
	cases := map[string]string{
		"https://github.com/x/y/releases/download/v1.2.3/GoPanel-linux-amd64": "1.2.3",
		"https://github.com/x/y/releases/download/2.0.0/GoPanel.zip":          "2.0.0",
		"https://example.com/gopanel-2.0.0.tar.gz":                            "", // 非 /download/ 模式不提取
		"https://example.com/download?ver=3.1.0":                              "",
		"":                                                                    "",
	}
	for in, want := range cases {
		if got := versionFromURL(in); strings.Compare(got, want) != 0 {
			t.Errorf("versionFromURL(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	if got := formatBytes(0); strings.Compare(got, "0 B") != 0 {
		t.Fatalf("formatBytes(0) = %q", got)
	}
	if got := formatBytes(1536); !strings.Contains(got, "KB") {
		t.Fatalf("formatBytes(1536) = %q", got)
	}
	if got := formatBytes(5 * 1024 * 1024); !strings.Contains(got, "MB") {
		t.Fatalf("formatBytes(5MB) = %q", got)
	}
}

func TestParseReleaseAPIResponse(t *testing.T) {
	// 响应为 Releases 数组，取首个正式版本
	body := []byte(`[{"tag_name":"v1.9.9","body":"Release 1.9.9","prerelease":false}]`)
	info, err := parseReleaseBodyForTest(body, ChannelStable)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(info.Version, "1.9.9") != 0 {
		t.Fatalf("Version 错误: %q", info.Version)
	}
	if strings.Compare(info.Body, "Release 1.9.9") != 0 {
		t.Fatalf("Body 错误: %q", info.Body)
	}
}

func TestParseReleaseAPISkipsPrerelease(t *testing.T) {
	body := []byte(`[{"tag_name":"v2.0.0-rc1","prerelease":true},{"tag_name":"v1.9.9","prerelease":false}]`)
	info, err := parseReleaseBodyForTest(body, ChannelStable)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Compare(info.Version, "1.9.9") != 0 {
		t.Fatalf("应跳过预发布取正式版，实际 %q", info.Version)
	}
}

func TestAssetName(t *testing.T) {
	// 附件名 = 裸二进制名 + .tar.gz（Release 附件一律是压缩包，ISSUE #238）
	cases := map[string]string{
		"linux/amd64": `GoPanel-linux-amd64.tar.gz`,
		"linux/arm64": `GoPanel-linux-arm64.tar.gz`,
		"linux/arm":   `GoPanel-linux-arm-softfloat.tar.gz`,
	}
	for key, want := range cases {
		parts := strings.Split(key, "/")
		if got := AssetName(parts[0], parts[1]); strings.Compare(got, want) != 0 {
			t.Fatalf("AssetName(%s) = %q, 期望 %q", key, got, want)
		}
	}
	// 裸二进制名是附件名去掉后缀，两侧必须同构（解包时按它定位包内文件）
	if strings.Compare(BinaryName(`linux`, `arm64`)+`.tar.gz`, AssetName(`linux`, `arm64`)) != 0 {
		t.Fatal("BinaryName 与 AssetName 应满足「裸名 + .tar.gz」关系")
	}
	if binariesReleased("linux", "amd64") == false && binariesReleased("linux", "arm64") == false {
		t.Fatal("至少主流平台应标记为已发布")
	}
}

// TestRollbackSwap 回滚测试：交换当前程序与备份（ELF 校验通过），
// 并移除待替换升级包；备份缺失或非 ELF 内容时拒绝。
func TestRollbackSwap(t *testing.T) {
	// 回滚前置依赖 syscall.Exec 原地重启（仅 Linux 支持，见 restart.go），
	// 其余平台 Rollback 直接拒绝，本用例只能在 Linux 上执行
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("回滚依赖原地重启，%s 平台不支持", runtime.GOOS)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, `gopanel`)
	// 注入程序路径钩子，使 Rollback / pendingFilePath 都落在临时目录
	executablePathHook = func() string { return target }
	t.Cleanup(func() { executablePathHook = nil })
	backup := target + backupSuffix
	pending := pendingFilePath()

	// 构造合法 ELF 文件（含 4 字节 ELF 头，满足体积下限）
	elf := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0}, minBinarySize)...)
	if err := os.WriteFile(target, elf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0x41}, minBinarySize)...), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pending, elf, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := UpgradeSvc.Rollback(); err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	// 当前位置应已是备份内容，备份位置应是原程序
	gotTarget, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读取目标文件失败: %v", err)
	}
	gotBackup, err := os.ReadFile(backup)
	if err != nil {
		t.Fatalf("读取备份文件失败: %v", err)
	}
	if gotTarget[4] != 0x41 {
		t.Fatal("回滚后当前程序应为备份版本")
	}
	if gotBackup[4] != 0x00 {
		t.Fatal("备份位置应保留原程序（可再次回滚切回）")
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatal("待替换升级包应被清除")
	}

	// 备份缺失 / 内容非法时拒绝
	if err := os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	// target 缺失 → Rename 失败
	if err := UpgradeSvc.Rollback(); err == nil {
		t.Fatal("程序缺失时回滚应失败")
	}
	if err := os.WriteFile(target, elf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, []byte("not an elf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := UpgradeSvc.Rollback(); !errors.Is(err, errNoBackup) {
		t.Fatalf("非 ELF 备份应拒绝, got %v", err)
	}
}

// parseReleaseBodyForTest 单测便捷入口：把 Releases JSON 响应体解析后按通道筛选
func parseReleaseBodyForTest(body []byte, channel string) (ReleaseInfo, error) {
	var releases []apiRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return ReleaseInfo{}, err
	}
	return parseReleaseAPIResponse(releases, channel)
}
