// install_id_test.go 设备 ID：硬件指纹模式、持久化与防漂移口径。
//
// 设备 ID 只有一条生成路径：license 库硬件指纹（64 位十六进制）。
// 通过替换包级 collectFingerprint 桩函数覆盖「指纹可用 / 不可用」两条路径；
// 旧实现的随机 ID 不做兼容——旧文件内容视为无效，首次运行按指纹重新生成。
package datashare

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liuyi178/library/license"
)

// stubFingerprint 替换指纹采集函数并返回恢复函数（测试结束还原真实采集）。
func stubFingerprint(t *testing.T, id string) {
	t.Helper()
	original := collectFingerprint
	collectFingerprint = func() string { return id }
	t.Cleanup(func() { collectFingerprint = original })
}

// fixedFingerprint 生成确定性的 64 位十六进制指纹串（模拟 license 硬件指纹）。
func fixedFingerprint(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:])
}

// TestInstallIDFingerprintStableAcrossReinstall 核心诉求：
// 设备 ID 来自硬件指纹时，删除 data/install-id（模拟重装 / --purge 清数据目录）
// 后重新生成仍得到**同一个 ID**——安装身份跨重装保持连续。
func TestInstallIDFingerprintStableAcrossReinstall(t *testing.T) {
	fp := fixedFingerprint("hw-fingerprint-v1")
	stubFingerprint(t, fp)

	dir := t.TempDir()
	resetInstallID()
	first := InstallID(dir)
	if strings.Compare(first, fp) != 0 {
		t.Fatalf("指纹模式应直接采用硬件指纹: %q != %q", first, fp)
	}

	// 模拟重装：数据目录整个消失（安装 ID 文件一并被删）
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("清理数据目录失败: %v", err)
	}
	resetInstallID()
	reinstalled := InstallID(dir)
	if strings.Compare(reinstalled, fp) != 0 {
		t.Fatalf("重装后应得到同一设备 ID（硬件指纹稳定）: %q != %q", reinstalled, fp)
	}
}

// TestInstallIDFilePreventsFingerprintDrift 硬件标识读取波动时不漂移：
// 已落盘的有效 ID 优先于重新计算的指纹——宁可维持已上报身份，不悄悄换 ID。
func TestInstallIDFilePreventsFingerprintDrift(t *testing.T) {
	dir := t.TempDir()

	stubFingerprint(t, fixedFingerprint("hw-v1"))
	resetInstallID()
	first := InstallID(dir)
	if strings.Compare(first, fixedFingerprint("hw-v1")) != 0 {
		t.Fatalf("首次应采用指纹: %q", first)
	}

	// 模拟硬件标识波动（如虚拟机换网卡导致指纹变化）
	stubFingerprint(t, fixedFingerprint("hw-v2"))
	resetInstallID()
	second := InstallID(dir)
	if strings.Compare(second, first) != 0 {
		t.Fatalf("已有有效 ID 文件时应保持原身份不漂移: %q != %q", second, first)
	}
}

// TestInstallIDOldRandomFileRegenerated 旧实现不做兼容：
// data/install-id 里遗留的 32 位随机 ID 视为无效，首次运行按硬件指纹重新生成。
func TestInstallIDOldRandomFileRegenerated(t *testing.T) {
	fp := fixedFingerprint("hw-migration-test")
	stubFingerprint(t, fp)

	dir := t.TempDir()
	oldRandom := strings.Repeat("a", 32) // 旧实现：32 位十六进制随机 ID
	if err := os.WriteFile(filepath.Join(dir, InstallIDFile), []byte(oldRandom), 0o600); err != nil {
		t.Fatalf("写入旧格式文件失败: %v", err)
	}
	resetInstallID()
	id := InstallID(dir)
	if strings.Compare(id, fp) != 0 {
		t.Fatalf("旧随机 ID 应视为无效并按指纹重建: %q != %q", id, fp)
	}
	// 落盘内容被替换为指纹
	data, err := os.ReadFile(filepath.Join(dir, InstallIDFile))
	if err != nil || strings.Compare(strings.TrimSpace(string(data)), fp) != 0 {
		t.Fatalf("落盘文件应更新为指纹: err=%v data=%q", err, data)
	}
}

// TestInstallIDNoHardwareSkipsReport 硬件标识全部不可用（极简容器环境，
// 指纹采集返回空串）时不产出 ID：返回空串让调用方跳过上报，也不写文件——
// 宁可不上报，也不上报「所有实例相同」的常量 ID。
func TestInstallIDNoHardwareSkipsReport(t *testing.T) {
	stubFingerprint(t, ``)

	dir := t.TempDir()
	resetInstallID()
	if id := InstallID(dir); strings.Compare(id, ``) != 0 {
		t.Fatalf("指纹不可用时应返回空串跳过上报，实际 %q", id)
	}
	if _, err := os.Stat(filepath.Join(dir, InstallIDFile)); !os.IsNotExist(err) {
		t.Fatal("指纹不可用时不应落盘任何 ID 文件")
	}
}

// TestInstallIDCorruptedFileRegenerates 损坏的 ID 文件视为无效并按指纹重建。
func TestInstallIDCorruptedFileRegenerates(t *testing.T) {
	fp := fixedFingerprint("hw-corrupted-test")
	stubFingerprint(t, fp)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, InstallIDFile), []byte("not-a-valid-id!!"), 0o600); err != nil {
		t.Fatalf("写入损坏文件失败: %v", err)
	}
	resetInstallID()
	if id := InstallID(dir); strings.Compare(id, fp) != 0 {
		t.Fatalf("损坏文件应触发指纹重建，实际 %q", id)
	}
}

// TestIsUsableFingerprint 指纹可用性判定：
// 空串与 sha256("") 常量（license 库对「无任何硬件标识」的返回值）都不可用——
// 若采用常量，所有该类实例会共用同一个设备 ID。
func TestIsUsableFingerprint(t *testing.T) {
	if isUsableFingerprint(``) {
		t.Fatal("空串应不可用")
	}
	if isUsableFingerprint(emptyFingerprint) {
		t.Fatal("空标识常量（sha256(\"\")）应不可用")
	}
	if !isUsableFingerprint(fixedFingerprint("real-hardware")) {
		t.Fatal("正常指纹应可用")
	}
}

// TestFingerprintDeterminism license 库指纹的确定性（守护依赖行为不被破坏）：
// 相同硬件标识 → 相同指纹；任一标识变化 → 不同指纹；全空 → sha256("") 常量
// （这正是 isUsableFingerprint 必须拦截它的原因）。
func TestFingerprintDeterminism(t *testing.T) {
	base := license.FingerprintSource{
		MachineID:    "machine-id-1",
		ProductUUID:  "product-uuid-1",
		BoardSerial:  "board-1",
		MACAddresses: []string{"aa:bb:cc:dd:ee:01", "aa:bb:cc:dd:ee:02"},
		DiskSerials:  []string{"disk-1", "disk-2"},
	}
	same := base
	if strings.Compare(base.Fingerprint(), same.Fingerprint()) != 0 {
		t.Fatal("相同硬件标识应产生相同指纹")
	}

	changed := base
	changed.MACAddresses = []string{"aa:bb:cc:dd:ee:01", "aa:bb:cc:dd:ee:03"}
	if strings.Compare(base.Fingerprint(), changed.Fingerprint()) == 0 {
		t.Fatal("硬件标识变化应产生不同指纹")
	}

	// 标识顺序不影响结果（库内排序保证）
	reordered := base
	reordered.MACAddresses = []string{"aa:bb:cc:dd:ee:02", "aa:bb:cc:dd:ee:01"}
	if strings.Compare(base.Fingerprint(), reordered.Fingerprint()) != 0 {
		t.Fatal("标识顺序不应影响指纹")
	}

	emptySource := license.FingerprintSource{}
	if empty := emptySource.Fingerprint(); strings.Compare(empty, emptyFingerprint) != 0 {
		t.Fatalf("全空标识应返回 sha256(\"\") 常量: %q != %q", empty, emptyFingerprint)
	}
}

// TestNormalizeInstallID 清洗口径：只接受 64 位小写十六进制（硬件指纹）；
// 旧实现的 32 位随机 ID、非十六进制、超长超短一律无效（按指纹重新生成）。
func TestNormalizeInstallID(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"64 位硬件指纹", strings.Repeat("f", 64), strings.Repeat("f", 64)},
		{"两侧空白剔除", "  " + strings.Repeat("b", 64) + "\n", strings.Repeat("b", 64)},
		{"旧实现 32 位随机 ID 不兼容", strings.Repeat("a", 32), ``},
		{"非十六进制字符拒绝", strings.Repeat("g", 64), ``},
		{"大写十六进制拒绝", strings.Repeat("F", 64), ``},
		{"超长拒绝", strings.Repeat("a", 65), ``},
		{"超短拒绝", strings.Repeat("a", 63), ``},
		{"空串拒绝", ``, ``},
	}
	for _, c := range cases {
		if got := normalizeInstallID(c.raw); strings.Compare(got, c.want) != 0 {
			t.Errorf("%s: normalizeInstallID(%q) = %q, want %q", c.name, c.raw, got, c.want)
		}
	}
}

// resetInstallID 清空包级缓存（测试专用）。
func resetInstallID() {
	installMu.Lock()
	installVal = ``
	installMu.Unlock()
}
