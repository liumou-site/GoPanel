package database

// monitor_test.go 监控采集的纯函数断言（不依赖本机是否跑着数据库）。
//
// 覆盖两类易回归的点：
//  1. 容器批处理输出（mysql -B / psql -A）的文本解析；
//  2. 指标格式化（字节、时长、百分比、千分位、离线原因截断）。

import (
	"strings"
	"testing"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

func TestParseTabRows(t *testing.T) {
	out := "3306\t8.0.36\r\n5000\t10.11.6\r\n\r\n"
	rows := parseTabRows(out)
	if len(rows) != 2 {
		t.Fatalf("应解析出 2 行，实际 %d 行: %v", len(rows), rows)
	}
	if len(rows[0]) != 2 || strings.Compare(rows[0][1], `8.0.36`) != 0 {
		t.Fatalf("首行字段解析错误: %v", rows[0])
	}
	if len(parseTabRows(``)) != 0 {
		t.Fatalf("空输出应返回空结果集")
	}
}

func TestStripClientNotice(t *testing.T) {
	out := "NOTICE: table bloat\nWARNING: deprecated\n16.4\t12\n"
	rows := parseTabRows(stripClientNotice(out))
	if len(rows) != 1 || strings.Compare(rows[0][0], `16.4`) != 0 {
		t.Fatalf("提示行未剔除干净: %v", rows)
	}
}

func TestHumanFormat(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{`字节 0`, humanBytes(`0`), `0 B`},
		{`字节 1536`, humanBytes(`1536`), `1.50 KB`},
		{`字节非法`, humanBytes(`N/A`), `N/A`},
		{`时长 59 秒`, humanDuration(`59`), `59 秒`},
		{`时长 90061 秒`, humanDuration(`90061`), `1 天 1 小时`},
		{`时长 7200 秒`, humanDuration(`7200`), `2 小时 0 分`},
		{`百分比`, percent(3, 10), `30.0`},
		{`百分比分母 0`, percent(3, 0), `-`},
		{`千分位`, withThousands(1234567), `1,234,567`},
		{`千分位负数`, withThousands(-1000), `-1,000`},
	}
	for _, c := range cases {
		if strings.Compare(c.got, c.want) != 0 {
			t.Errorf("%s: 期望 %q，实际 %q", c.name, c.want, c.got)
		}
	}
}

func TestMetricFallback(t *testing.T) {
	if got := metric(`version`, `版本`, ``, ``); strings.Compare(got.Value, `-`) != 0 {
		t.Fatalf("空指标值应回退为 -，实际 %q", got.Value)
	}
	groups := []database.MonitorGroup{
		{Title: `概览`, Metrics: []database.MonitorMetric{
			{Key: `version`, Label: `版本`, Value: `-`},
			{Key: `version`, Label: `版本`, Value: `16.4`},
		}},
	}
	if got := metricValue(groups, `version`); strings.Compare(got, `16.4`) != 0 {
		t.Fatalf("应取到实际版本，实际 %q", got)
	}
}

func TestRedisKeyspaceKeys(t *testing.T) {
	info := map[string]string{
		`db0`:               `keys=3,expires=1,avg_ttl=0`,
		`db1`:               `keys=5,expires=0,avg_ttl=0`,
		`dbx`:               `keys=99`, // 非纯数字后缀，忽略
		`connected_clients`: `7`,
	}
	if got := redisKeyspaceKeys(info); strings.Compare(got, `8`) != 0 {
		t.Fatalf("键总数应为 8，实际 %q", got)
	}
}

func TestRedisAofState(t *testing.T) {
	if strings.Compare(redisAofState(`1`), `已开启`) != 0 || strings.Compare(redisAofState(`0`), `未开启`) != 0 {
		t.Fatalf("AOF 开关转换错误")
	}
	if strings.Compare(redisAofState(``), ``) != 0 {
		t.Fatalf("空值应原样返回")
	}
}

func TestMonitorErrorText(t *testing.T) {
	msg := monitorErrorText(errText("dial tcp: lookup db.example.com\n: no such host"))
	if strings.Contains(msg, "\n") {
		t.Fatalf("离线原因应压成单行: %q", msg)
	}
	long := monitorErrorText(errText(strings.Repeat(`x`, monitorErrorLimit+20)))
	if len([]rune(long)) != monitorErrorLimit+1 || !strings.HasSuffix(long, `…`) {
		t.Fatalf("超长原因应截断并加省略号，实际长度 %d", len([]rune(long)))
	}
	if strings.Compare(monitorErrorText(nil), `采集失败`) != 0 {
		t.Fatalf("空错误应回退为默认文案")
	}
}

// errText 构造一个只带文本的错误（避免测试里引入额外依赖）。
type errText string

func (e errText) Error() string { return string(e) }
