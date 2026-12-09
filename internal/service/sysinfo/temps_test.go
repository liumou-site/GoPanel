// temps_test.go 温度采集单元测试：基于临时目录构造伪造的 hwmon /
// thermal_zone 目录树，验证传感器归类（CPU / 内存 / 磁盘）与降级行为；
// smartctl 输出解析用固定文本验证，不依赖真实磁盘。
package sysinfo

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// hwmonSpec 伪造 hwmon 芯片的构造参数
type hwmonSpec struct {
	dirName string            // hwmon 子目录名（如 hwmon0）
	chip    string            // 芯片名（name 文件内容）
	temps   map[string]string // tempN_input / tempN_label 文件
	device  string            // device 链接目标设备名（可空）
}

// writeSensor 按 spec 在 hwmon 根下构造一个 hwmon 目录
func writeSensor(t *testing.T, root string, spec hwmonSpec) {
	t.Helper()
	dir := filepath.Join(root, spec.dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, `name`), []byte(spec.chip), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, value := range spec.temps {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Compare(spec.device, ``) != 0 {
		// device 链接的 basename 即设备名（真实内核里指向 /sys/devices/.../<device>）
		target := filepath.Join(root, `..`, `devices`, spec.device)
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, `device`)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCollectHwmonTemps(t *testing.T) {
	// 用例需创建 device 符号链接，Windows 普通权限不允许
	if strings.Compare(runtime.GOOS, `windows`) == 0 {
		t.Skip("创建符号链接需要特权，Windows 跳过")
	}
	root := t.TempDir()
	hwmon := filepath.Join(root, `hwmon`)
	thermal := filepath.Join(root, `thermal`)
	for _, dir := range []string{hwmon, thermal} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// CPU（k10temp，无 label 回退芯片名）
	writeSensor(t, hwmon, hwmonSpec{dirName: `hwmon0`, chip: `k10temp`, temps: map[string]string{`temp1_input`: `45500`}})
	// NVMe 磁盘（device → nvme0）
	writeSensor(t, hwmon, hwmonSpec{dirName: `hwmon1`, chip: `nvme`, temps: map[string]string{`temp1_input`: `41000`, `temp1_label`: `Composite`}, device: `nvme0`})
	// SATA 磁盘（drivetemp，device → sda）
	writeSensor(t, hwmon, hwmonSpec{dirName: `hwmon2`, chip: `drivetemp`, temps: map[string]string{`temp1_input`: `38000`}, device: `sda`})
	// 内存（jc42 DIMM 传感器）
	writeSensor(t, hwmon, hwmonSpec{dirName: `hwmon3`, chip: `jc42`, temps: map[string]string{`temp1_input`: `35000`}})
	// 无关芯片不应进入任何分类
	writeSensor(t, hwmon, hwmonSpec{dirName: `hwmon4`, chip: `acpitz`, temps: map[string]string{`temp1_input`: `27000`}})

	temps := collectHwmonTemps(hwmon, thermal)
	if !temps.Available {
		t.Fatal("应判定为可用")
	}
	if temps.CPU == nil || temps.CPU.Celsius != 45.5 {
		t.Fatalf("CPU 温度异常: %+v", temps.CPU)
	}
	if len(temps.Memory) != 1 || temps.Memory[0].Celsius != 35 {
		t.Fatalf("内存温度异常: %+v", temps.Memory)
	}
	if len(temps.Disks) != 2 {
		t.Fatalf("磁盘温度应 2 块: %+v", temps.Disks)
	}
	if strings.Compare(temps.Disks[0].Device, `nvme0`) != 0 || temps.Disks[0].Celsius != 41 || strings.Compare(temps.Disks[0].Source, `hwmon`) != 0 {
		t.Fatalf("nvme 温度异常: %+v", temps.Disks[0])
	}
	if strings.Compare(temps.Disks[1].Device, `sda`) != 0 || temps.Disks[1].Celsius != 38 {
		t.Fatalf("sda 温度异常: %+v", temps.Disks[1])
	}
}

func TestCollectHwmonTempsEmpty(t *testing.T) {
	root := t.TempDir()
	temps := collectHwmonTemps(filepath.Join(root, `missing`), filepath.Join(root, `missing2`))
	if temps.Available {
		t.Fatal("空数据不应判定为可用")
	}
	if temps.CPU != nil || len(temps.Memory) != 0 || len(temps.Disks) != 0 {
		t.Fatalf("空数据不应有读数: %+v", temps)
	}
}

func TestSmartctlTemperatureParse(t *testing.T) {
	// 真实的 smartctl 输出（bin 留空走不可执行路径 → 仅验证解析函数时直接构造）
	// 这里通过执行一个 shell 脚本模拟 smartctl 输出（跳过 Windows）
	if os.PathSeparator == '\\' {
		t.Skip("跳过 Windows")
	}
	smart := filepath.Join(t.TempDir(), `smartctl`)
	script := `#!/bin/sh
cat <<'EOF'
smartctl 7.2 2020-12-30 r5155 [x86_64-linux-5.15] (local build)
=== START OF READ SMART DATA SECTION ===
SMART Attributes Data Unit revision: 16
Vendor Specific SMART Attributes with Thresholds:
ID# ATTRIBUTE_NAME          FLAG     VALUE WORST THRESH TYPE      UPDATED  WHEN_FAILED RAW_VALUE
  9 Power_On_Hours          0x0032   091   091   000    Old_age   Always       -       8122
194 Temperature_Celsius     0x0022   038   053   000    Old_age   Always       -       38 (0 15 0 0 0)
EOF
`
	if err := os.WriteFile(smart, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	celsius, ok := smartctlTemperature(smart, `/dev/sda`)
	if !ok || celsius != 38 {
		t.Fatalf("SATA 温度解析 = %v %v, 期望 38", celsius, ok)
	}

	nvmeScript := `#!/bin/sh
cat <<'EOF'
=== START OF SMART DATA SECTION ===
SMART/Health Information (NVMe Log 0x02)
Critical Warning: 0x00
Temperature: 41 Celsius
EOF
`
	smartNvme := filepath.Join(t.TempDir(), `smartctl`)
	if err := os.WriteFile(smartNvme, []byte(nvmeScript), 0o755); err != nil {
		t.Fatal(err)
	}
	celsius, ok = smartctlTemperature(smartNvme, `/dev/nvme0`)
	if !ok || celsius != 41 {
		t.Fatalf("NVMe 温度解析 = %v %v, 期望 41", celsius, ok)
	}
}
