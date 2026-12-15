// monitor.go 数据库实例监控：以实例为单位采集运行指标。
//
// 产品口径：监控只认「实例」，不区分本机容器 / 宿主机安装 / 远程连接。同一实例
// 不论来源都走同一套采集逻辑（执行器内部自行决定直连还是容器内取数），采集不到
// 的指标按类型省略；指标分组随实际数据库类型（MySQL/MariaDB、PostgreSQL、
// Redis/Valkey、MongoDB）变化，前端按 kind 渲染。
//
// 各类型的采集实现按类型拆文件（monitor_mysql.go / monitor_pg.go /
// monitor_redis.go / monitor_mongo.go），本文件只放编排与公共格式化。
package database

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

const (
	// monitorConcurrency 并发采集的实例数上限，避免大量实例串行拖慢整页。
	monitorConcurrency = 6
	// monitorConnectSeconds 监控建连超时（秒）：实例失联时尽快返回离线。
	monitorConnectSeconds = 5
	// monitorErrorLimit 离线原因的最大字符数，避免把长堆栈整段吐给前端。
	monitorErrorLimit = 160
)

// MonitorInstances 采集全部实例的监控数据（按实例 id 升序返回）。
//
// 单个实例采集失败不会让整个接口报错：失败实例以 Online=false + Message
// 返回，由前端灰显，不影响其余实例。
func (s *Service) MonitorInstances(ctx context.Context) ([]*database.DatabaseMonitorView, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := s.repo.ListAll(``)
	if err != nil {
		return nil, err
	}
	views := make([]*database.DatabaseMonitorView, len(items))
	sem := make(chan struct{}, monitorConcurrency)
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Add(1)
		go func(i int, item *database.Database) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			fillLegacyEngineView(item)
			views[i] = monitorOne(item)
		}(i, item)
	}
	wg.Wait()
	return views, nil
}

// monitorOne 采集单个实例；任何失败都收敛为「离线 + 原因」。
func monitorOne(item *database.Database) *database.DatabaseMonitorView {
	view := &database.DatabaseMonitorView{
		Uuid:        item.Uuid,
		Name:        item.Name,
		Type:        item.Type,
		Kind:        database.NormalizeType(item.Type),
		Engine:      item.Engine,
		EngineOwner: item.EngineOwner,
		Target:      monitorTarget(item),
		Version:     item.Version,
		CollectedAt: time.Now().Unix(),
	}
	// 监控建连用较短超时：失联实例不应把整页拖到默认 30 秒。
	probe := *item
	probe.Timeout = monitorConnectSeconds

	start := time.Now()
	var groups []database.MonitorGroup
	var err error
	switch view.Kind {
	case database.TypeMySQL:
		groups, err = monitorMysqlInstance(&probe)
	case database.TypePostgresql:
		groups, err = monitorPostgresqlInstance(&probe)
	case database.TypeRedis:
		groups, err = monitorRedisInstance(&probe)
	case database.TypeMongodb:
		groups, err = monitorMongodbInstance(&probe)
	default:
		err = ErrUnsupportedType
	}
	view.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		view.Message = monitorErrorText(err)
		return view
	}
	view.Online = true
	view.Groups = groups
	if v := metricValue(groups, `version`); strings.Compare(v, ``) != 0 {
		view.Version = v
	}
	return view
}

// monitorTarget 生成监控卡片上的连接目标（容器名为地址时原样展示）。
func monitorTarget(item *database.Database) string {
	if strings.Compare(item.Address, ``) == 0 {
		return ``
	}
	if strings.HasPrefix(item.Address, `/`) || item.Port == 0 {
		return item.Address
	}
	return fmt.Sprintf(`%s:%d`, item.Address, item.Port)
}

// group 组装指标分组。
func group(title string, metrics ...database.MonitorMetric) database.MonitorGroup {
	return database.MonitorGroup{Title: title, Metrics: metrics}
}

// metric 构造单条指标；空值统一显示 "-"，避免前端出现空白格。
func metric(key, label, value, unit string) database.MonitorMetric {
	if strings.Compare(strings.TrimSpace(value), ``) == 0 {
		value = `-`
	}
	return database.MonitorMetric{Key: key, Label: label, Value: value, Unit: unit}
}

// metricValue 从指标分组中取指定键的值（用于回填实际版本）。
func metricValue(groups []database.MonitorGroup, key string) string {
	for _, g := range groups {
		for _, m := range g.Metrics {
			if strings.EqualFold(m.Key, key) && strings.Compare(m.Value, `-`) != 0 {
				return m.Value
			}
		}
	}
	return ``
}

// lowerKeyMap 构造小写键索引：MySQL 的 SHOW 输出键名首字母大写（Uptime、Threads_connected…）。
func lowerKeyMap(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[strings.ToLower(k)] = v
	}
	return out
}

// parseNum 解析数值字符串（空或非法返回 0）。
func parseNum(v string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0
	}
	return n
}

// formatFloat 按指定小数位输出数值。
func formatFloat(v float64, prec int) string {
	return strconv.FormatFloat(v, 'f', prec, 64)
}

// humanCount 给整数加千分位；非整数原样返回。
func humanCount(v string) string {
	trimmed := strings.TrimSpace(v)
	if strings.Compare(trimmed, ``) == 0 {
		return ``
	}
	n, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		// serverStatus 里个别计数可能是浮点或带单位文本，原样展示
		return trimmed
	}
	return withThousands(n)
}

// withThousands 整数千分位格式化。
func withThousands(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, ch := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	return b.String()
}

// humanBytes 把字节数格式化为 B/KB/MB/GB/TB。
func humanBytes(v string) string {
	trimmed := strings.TrimSpace(v)
	if strings.Compare(trimmed, ``) == 0 {
		return ``
	}
	n, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || n < 0 {
		return trimmed
	}
	units := []string{`B`, `KB`, `MB`, `GB`, `TB`, `PB`}
	i := 0
	for n >= 1024 && i < len(units)-1 {
		n /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf(`%d %s`, int64(n), units[i])
	}
	return fmt.Sprintf(`%.2f %s`, n, units[i])
}

// humanDuration 把秒数格式化为「x 天 y 小时」这类紧凑文本。
func humanDuration(v string) string {
	trimmed := strings.TrimSpace(v)
	if strings.Compare(trimmed, ``) == 0 {
		return ``
	}
	seconds, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || seconds < 0 {
		return trimmed
	}
	total := int64(seconds)
	switch {
	case total >= 86400:
		return fmt.Sprintf(`%d 天 %d 小时`, total/86400, (total%86400)/3600)
	case total >= 3600:
		return fmt.Sprintf(`%d 小时 %d 分`, total/3600, (total%3600)/60)
	case total >= 60:
		return fmt.Sprintf(`%d 分 %d 秒`, total/60, total%60)
	default:
		return fmt.Sprintf(`%d 秒`, total)
	}
}

// humanAgo 把 Unix 秒时间戳格式化为「x 分钟前」。
func humanAgo(v string) string {
	seconds, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || seconds <= 0 {
		return ``
	}
	return humanDuration(strconv.FormatInt(time.Now().Unix()-seconds, 10)) + `前`
}

// percent 计算百分比（保留一位小数）；分母为 0 时返回 "-"。
func percent(numerator, denominator float64) string {
	if denominator <= 0 {
		return `-`
	}
	return formatFloat(numerator/denominator*100, 1)
}

// monitorErrorText 归一化离线原因：压成单行并截断，避免超长报错撑破卡片。
func monitorErrorText(err error) string {
	msg := ``
	if err != nil {
		msg = strings.Join(strings.Fields(strings.TrimSpace(err.Error())), ` `)
	}
	if strings.Compare(msg, ``) == 0 {
		msg = `采集失败`
	}
	runes := []rune(msg)
	if len(runes) > monitorErrorLimit {
		msg = string(runes[:monitorErrorLimit]) + `…`
	}
	return msg
}
