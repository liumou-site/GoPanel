// system_test.go 系统设置域纯函数测试：主机名校验、时区校验、
// NTP 服务器地址解析与校验、SNTP 时间戳编解码。
// 依赖系统命令与真实网络的路径不在测试范围（runCommand 为注入点）。
package settings

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestValidateHostname 主机名格式校验。
func TestValidateHostname(t *testing.T) {
	valid := []string{`server-01`, `a`, `panel.example.com`, `Web-1.Example.COM.`}
	for _, name := range valid {
		if err := ValidateHostname(name); err != nil {
			t.Fatalf("ValidHostname(%q) 不应报错: %v", name, err)
		}
	}
	invalid := []string{``, `-abc`, `abc-`, `a..b`, `a b`, strings.Repeat(`a`, 64), strings.Repeat(`a.`, 130) + `c`}
	for _, name := range invalid {
		if err := ValidateHostname(name); err == nil {
			t.Fatalf("ValidHostname(%q) 应报错", name)
		}
	}
}

// TestTimezonePattern 时区名校验（合法名 + 拒绝路径穿越与空值）。
// IANA 允许多级（America/Argentina/Buenos_Aires），层级数不设上限，
// 语义合法性由 ValidateTimezone 的 zoneinfo 存在性校验兜底。
func TestTimezonePattern(t *testing.T) {
	valid := []string{`Asia/Shanghai`, `UTC`, `Etc/GMT+8`, `America/Argentina/Buenos_Aires`}
	for _, tz := range valid {
		if !timezonePattern.MatchString(tz) {
			t.Fatalf("时区 %q 应匹配合法格式", tz)
		}
	}
	invalid := []string{``, `../etc`, `UTC;rm`, `Asia/Shanghai/../Europe/London`}
	for _, tz := range invalid {
		if timezonePattern.MatchString(tz) {
			t.Fatalf("时区 %q 不应匹配合法格式", tz)
		}
	}
}

// TestSplitNTPHost NTP 服务器地址解析：默认端口、显式端口、IPv6、非法输入。
func TestSplitNTPHost(t *testing.T) {
	host, port, err := splitNTPHost(`ntp.aliyun.com`)
	if err != nil || strings.Compare(host, `ntp.aliyun.com`) != 0 || strings.Compare(port, `123`) != 0 {
		t.Fatalf("默认端口解析异常: %s %s %v", host, port, err)
	}
	host, port, err = splitNTPHost(`time.example.com:1113`)
	if err != nil || strings.Compare(host, `time.example.com`) != 0 || strings.Compare(port, `1113`) != 0 {
		t.Fatalf("显式端口解析异常: %s %s %v", host, port, err)
	}
	for _, bad := range []string{``, `a b`, `host:0`, `host:99999`, `host:name`} {
		if _, _, err := splitNTPHost(bad); err == nil {
			t.Fatalf("splitNTPHost(%q) 应报错", bad)
		}
	}
}

// TestNTPTimeRoundTrip SNTP 时间戳编解码往返（秒级 + 亚秒精度）。
// 32 位 NTP 秒在 2036 年回绕，测试只用 2036 年内的时间。
func TestNTPTimeRoundTrip(t *testing.T) {
	// 1700000000 = 2023-11，1893456000 = 2030-01（NTP 秒均未溢出 uint32）
	for _, base := range []int64{1700000000, 1893456000} {
		for _, ns := range []int64{0, 250000000, 999999999} {
			at := time.Unix(base, ns)
			packet := make([]byte, 8)
			bigEndianPutUint32(packet[0:4], ntpSeconds(at))
			bigEndianPutUint32(packet[4:8], ntpFraction(at))
			got := fromNTPTime(packet)
			if got.Unix() != base {
				t.Fatalf("秒往返失败: 期望 %d 实际 %d", base, got.Unix())
			}
			// 小数部分精度 1/2^32 秒（约 0.23ns），允许 ±5ms 以内误差
			diff := got.Sub(at)
			if diff < -5*time.Millisecond || diff > 5*time.Millisecond {
				t.Fatalf("亚秒往返误差过大: %v", diff)
			}
		}
	}
}

// TestTimezoneList 时区列表：宿主有 zoneinfo 时上海置顶、不含杂项且全部可过校验。
func TestTimezoneList(t *testing.T) {
	if _, err := os.Stat(zoneinfoDir); err != nil {
		t.Skip(`宿主无 zoneinfo 目录，跳过`)
	}
	zones := TimezoneList()
	if len(zones) == 0 {
		t.Fatalf("时区列表不应为空")
	}
	if strings.Compare(zones[0], `Asia/Shanghai`) != 0 {
		t.Fatalf("首个时区应为 Asia/Shanghai，实际 %s", zones[0])
	}
	for _, tz := range zones {
		if strings.HasPrefix(tz, `right/`) || strings.HasPrefix(tz, `posix/`) ||
			strings.Contains(tz, `.tab`) || strings.Contains(tz, `leapseconds`) {
			t.Fatalf("列表混入非时区项: %s", tz)
		}
		if err := ValidateTimezone(tz); err != nil {
			t.Fatalf("列表项应通过校验: %s (%v)", tz, err)
		}
	}
}

// TestTimeSyncTestTaskRejectsInvalidServer 非法服务器地址不创建后台任务，直接报错。
func TestTimeSyncTestTaskRejectsInvalidServer(t *testing.T) {
	for _, server := range []string{``, `bad host`, `host:0`, `host:99999`} {
		if _, err := TimeSyncTestTask(server); err == nil {
			t.Fatalf("TimeSyncTestTask(%q) 应返回参数错误", server)
		}
	}
}

// bigEndianPutUint32 测试内直接使用 encoding/binary 的小封装（避免逐处 import）。
func bigEndianPutUint32(b []byte, v uint32) {
	b[0] = byte(v >> 24)
	b[1] = byte(v >> 16)
	b[2] = byte(v >> 8)
	b[3] = byte(v)
}
