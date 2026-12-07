package nerdctlapi

import "testing"

func TestParseNetIO(t *testing.T) {
	rx, tx := parseNetIO(`1.5MiB / 300KiB`)
	if rx != 1572864 || tx != 307200 {
		t.Fatalf(`解析结果 = %d/%d，期望 1572864/307200`, rx, tx)
	}
	if rx, tx := parseNetIO(`0B / 0B`); rx != 0 || tx != 0 {
		t.Fatalf(`零流量应为 0，实际 %d/%d`, rx, tx)
	}
	if rx, tx := parseNetIO(`1MB`); rx != 1000000 || tx != 0 {
		t.Fatalf(`单段输出应只填接收，实际 %d/%d`, rx, tx)
	}
}
