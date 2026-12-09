// journal_test.go journald 上限配置的纯函数与落盘内容：容量字面量校验、
// 多文件按键合并读取、drop-in 写入形态。exec 生效链路（restart / vacuum）
// 依赖 systemd 宿主，不在单测覆盖范围（handler 层仅透传）。
package hostconfig

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestValidateSize 容量字面量：合法形态归一化（去空白、大写单位），
// 非法形态与过小值拒绝；必填 / 可选两种口径分开验。
// 归一化结果必须能直接用于 journald.conf 与 journalctl --vacuum-size：
// systemd 的 parse_size 后缀大小写敏感，只认 K/M/G/T，不接受 GiB。
func TestValidateSize(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		want  string
		fails bool
		biz   string
	}{
		{raw: `1G`, want: `1G`},
		{raw: ` 512M `, want: `512M`},
		{raw: `2g`, want: `2G`},   // 小写输入必须转成大写，否则 journalctl 报 Failed to parse vacuum size
		{raw: `2GiB`, want: `2G`}, // iB 变体 systemd 不认，按 1024 进制折算成 G
		{raw: `2MB`, want: `2M`},
		{raw: `10M`, want: `10M`}, // 纯数字字节形态另验（见下方 1024 拒绝）
		{raw: `1.5g`, want: `1.5G`},
		{raw: `Infinity`, want: `infinity`},
		{raw: ``, want: ``, biz: `optional`}, // 非必填：空 = 不配置
		{raw: `abc`, fails: true},
		{raw: `1X`, fails: true},
		{raw: `10K`, fails: true, biz: `required`},  // 过小（< 1 MiB）拒绝
		{raw: `1024`, fails: true, biz: `required`}, // 裸字节数过小同样拒绝
		{raw: ``, fails: true, biz: `required`},     // 必填：空拒绝
	} {
		required := strings.Compare(tc.biz, `optional`) != 0
		got, err := validateSize(tc.raw, required)
		if tc.fails {
			if err == nil {
				t.Errorf("validateSize(%q) 应拒绝，实际返回 %q", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("validateSize(%q) 不应报错: %v", tc.raw, err)
			continue
		}
		if strings.Compare(got, tc.want) != 0 {
			t.Errorf("validateSize(%q) = %q，期望 %q", tc.raw, got, tc.want)
		}
	}
}

// TestSizeToBytes 容量字面量换算：单位阶梯与下限判定一致。
func TestSizeToBytes(t *testing.T) {
	if got := sizeToBytes(`1G`); got != 1<<30 {
		t.Errorf("sizeToBytes(1G) = %d，期望 %d", got, uint64(1)<<30)
	}
	if got := sizeToBytes(`512M`); got != 512<<20 {
		t.Errorf("sizeToBytes(512M) = %d，期望 %d", got, uint64(512)<<20)
	}
	if got := sizeToBytes(`2gib`); got != 2<<30 {
		t.Errorf("sizeToBytes(2gib) = %d，期望 %d", got, uint64(2)<<30)
	}
}

// TestReadJournalConfMerge 多文件的生效值合并：主配置 → drop-in 按字典序
// 逐键覆盖（与 systemd 的 last-wins 合并一致），注释与空赋值不算配置。
func TestReadJournalConfMerge(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("写 %s 失败: %v", name, err)
		}
		return path
	}
	main := write(`journald.conf`, `
[Journal]
#SystemMaxUse=2G
SystemMaxUse=4G
SystemKeepFree=1G
`)
	dropA := write(`01-a.conf`, "[Journal]\nSystemMaxUse=2G\n")
	dropB := write(`10-gopanel.conf`, "[Journal]\nSystemMaxUse=1G\n")

	// 主配置
	max, keep, ok := readJournalConf(main)
	if !ok || strings.Compare(max, `4G`) != 0 || strings.Compare(keep, `1G`) != 0 {
		t.Fatalf("主配置解析不符: max=%q keep=%q ok=%v", max, keep, ok)
	}
	// drop-in 字典序：后者覆盖前者
	if max, _, _ = readJournalConf(dropA); strings.Compare(max, `2G`) != 0 {
		t.Fatalf("dropA 解析不符: %q", max)
	}
	if max, _, _ = readJournalConf(dropB); strings.Compare(max, `1G`) != 0 {
		t.Fatalf("dropB 解析不符: %q", max)
	}
}

// TestWriteJournalDropIn drop-in 内容形态：[Journal] 段 + 必写 SystemMaxUse +
// 可选 SystemKeepFree（未配置不写键），目录 0750 / 文件 0600（journald 以
// root 运行可读，其它用户无需访问），目录自动创建。
func TestWriteJournalDropIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), `conf.d`, `gopanel.conf`)

	if err := writeJournalDropIn(path, `1G`, ``); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	data, err := os.ReadFile(path) // #nosec G304 -- 测试读刚落盘的临时文件
	if err != nil {
		t.Fatalf("读回失败: %v", err)
	}
	text := string(data)
	for _, want := range []string{`[Journal]`, `SystemMaxUse=1G`} {
		if !strings.Contains(text, want) {
			t.Errorf("drop-in 缺少 %q: %s", want, text)
		}
	}
	if strings.Contains(text, `SystemKeepFree`) {
		t.Errorf("未配置 SystemKeepFree 时不应写键: %s", text)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat 失败: %v", err)
	}
	// Windows 不保留 Unix 权限位，0600 断言只在类 Unix 上有效
	if strings.Compare(runtime.GOOS, `windows`) != 0 && info.Mode().Perm() != 0o600 {
		t.Fatalf("drop-in 权限应为 0600，实际 %v", info.Mode().Perm())
	}

	// 配了 keepFree 时应一起写入
	if err = writeJournalDropIn(path, `1G`, `512M`); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	data, _ = os.ReadFile(path) // #nosec G304 -- 同上
	if !strings.Contains(string(data), `SystemKeepFree=512M`) {
		t.Errorf("配置了 SystemKeepFree 应写入: %s", data)
	}
}

// TestHumanSize 体积展示：B / KiB / GiB 阶梯。
func TestHumanSize(t *testing.T) {
	if got := humanSize(512); strings.Compare(got, `512 B`) != 0 {
		t.Errorf("humanSize(512) = %q", got)
	}
	if got := humanSize(1 << 20); strings.Compare(got, `1.00 MiB`) != 0 {
		t.Errorf("humanSize(1MiB) = %q", got)
	}
	if got := humanSize(3 << 30); strings.Compare(got, `3.00 GiB`) != 0 {
		t.Errorf("humanSize(3GiB) = %q", got)
	}
}
