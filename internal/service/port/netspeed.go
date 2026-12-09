// netspeed.go 进程实时网速采集（TCP 上传 / 下载）。
//
// 内核的 /proc/net/{tcp,udp} 不暴露逐连接字节计数，纯 /proc 方案拿不到
// 网速；本实现改用 iproute2 的 ss（几乎所有发行版自带）：
//
//	ss -tinop state established
//
// -i 输出 tcp_info 的 bytes_sent / bytes_received 累计字节，-p 输出所属
// 进程（root 下与 /proc inode 关联等价）。两次采样按连接四元组做差值
// 得到每连接速率，再按 PID 聚合为进程级上传 / 下载速度。
//
// 限制：仅 TCP（UDP 无逐套接字字节计数器）；需要 root 与 ss 命令；
// 二进制宿主机安装下 ss 命令直接在本机执行。
package port

import (
	"sort"
	"strings"
	"sync"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// netSpeedIntervalMs 两次采样的最小间隔（毫秒）：间隔过短差值噪声大，
// 期间内的重复请求直接返回上一次结果。
const netSpeedIntervalMs = 1500

// ssTimeout ss 命令超时（秒）
const ssTimeout = 5

// speedSample 单个连接的字节计数快照
type speedSample struct {
	sent uint64 // 累计发送字节（tcp_info bytes_sent）
	recv uint64 // 累计接收字节（tcp_info bytes_received）
}

// speedConn 单个连接的采样解析结果
type speedConn struct {
	key     string      // 连接标识：local-peer（TCP 四元组在连接存续期唯一）
	process string      // 进程名（取自 users:(("name",pid=..))）
	pids    []int       // 所属进程号（线程场景可能多个，聚合时归并）
	sample  speedSample // 本轮采样的字节计数快照
}

// ProcessNet 进程实时网速
type ProcessNet struct {
	PID     int     `json:"pid"`     // 进程号
	Process string  `json:"process"` // 进程名
	Conns   int     `json:"conns"`   // 计入速率的有效连接数
	Up      float64 `json:"up"`      // 上传速度（字节/秒）
	Down    float64 `json:"down"`    // 下载速度（字节/秒）
}

// NetSpeedResult 进程网速查询结果
type NetSpeedResult struct {
	Available  bool          `json:"available"`   // ss 命令是否可用（不可用时 list 为空）
	Msg        string        `json:"msg"`         // 不可用时的提示
	IntervalMs int64         `json:"interval_ms"` // 本次速率的采样间隔（毫秒）
	SampledAt  int64         `json:"sampled_at"`  // 采样时间（Unix 秒）
	List       []*ProcessNet `json:"list"`        // 按总速率降序
	Total      int           `json:"total"`       // 进程数量
}

// netSpeedCollector 进程网速采集器（保留上次采样用于差值计算）
type netSpeedCollector struct {
	mu           sync.Mutex             // 差值计算与快照读写锁
	last         map[string]speedSample // 上次采样：连接标识 → 字节计数
	lastAt       time.Time              // 上次采样时间（差值计算的时间基准）
	lastResult   *NetSpeedResult        // 缓存结果（最小采样间隔内的重复请求直接返回）
	lastResultAt time.Time              // 缓存结果写入时间（判断缓存是否过期）
	// sampleFn 采样函数（测试注入用；nil 时执行真实 ss 命令）
	sampleFn func() []speedConn
	// availableFn 可用性检测函数（测试注入用；nil 时检测真实 ss 命令）
	availableFn func() bool
}

// newNetSpeedCollector 创建采集器
func newNetSpeedCollector() *netSpeedCollector {
	return &netSpeedCollector{last: map[string]speedSample{}}
}

// collect 返回当前进程网速（两次调用间隔小于最小采样间隔时返回缓存结果）
func (n *netSpeedCollector) collect() *NetSpeedResult {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.lastResult != nil && time.Since(n.lastResultAt) < time.Duration(netSpeedIntervalMs)*time.Millisecond {
		return n.lastResult
	}
	result := &NetSpeedResult{List: []*ProcessNet{}}
	available := n.available
	if n.availableFn != nil {
		available = n.availableFn
	}
	if !available() {
		result.Msg = `未检测到 ss 命令（iproute2），无法采集进程网速`
		return result
	}
	now := time.Now()
	sampleFn := n.sampleFn
	if sampleFn == nil {
		sampleFn = n.sample
	}
	conns := sampleFn()
	// 与上次采样做差值；四元组相同但计数回退（连接被复用）时按 0 处理
	perPID := map[int]*ProcessNet{}
	used := make(map[string]struct{}, len(conns))
	for _, conn := range conns {
		used[conn.key] = struct{}{}
		if len(conn.pids) == 0 || (conn.sample.sent == 0 && conn.sample.recv == 0) {
			continue
		}
		var up, down float64
		if prev, ok := n.last[conn.key]; ok {
			dt := now.Sub(n.lastAt).Seconds()
			if dt > 0 {
				if conn.sample.sent > prev.sent {
					up = float64(conn.sample.sent-prev.sent) / dt
				}
				if conn.sample.recv > prev.recv {
					down = float64(conn.sample.recv-prev.recv) / dt
				}
			}
		}
		if up == 0 && down == 0 {
			continue // 无流量的连接不展示，只保留有速率的进程
		}
		for _, pid := range conn.pids {
			item := perPID[pid]
			if item == nil {
				item = &ProcessNet{PID: pid, Process: conn.process}
				perPID[pid] = item
			}
			item.Up += up
			item.Down += down
			item.Conns++
		}
	}
	// 记录本轮采样间隔（须在覆盖 lastAt 之前计算）
	sampleInterval := n.intervalOf(now)
	// 记录本轮快照（含本轮全部连接，供下轮差值）
	for _, conn := range conns {
		n.last[conn.key] = conn.sample
	}
	for key := range n.last {
		if _, ok := used[key]; !ok {
			delete(n.last, key) // 连接已关闭，清掉旧快照
		}
	}
	n.lastAt = now
	for _, item := range perPID {
		result.List = append(result.List, item)
	}
	sort.Slice(result.List, func(i, j int) bool {
		return result.List[i].Up+result.List[i].Down > result.List[j].Up+result.List[j].Down
	})
	result.Available = true
	result.IntervalMs = sampleInterval.Milliseconds()
	result.SampledAt = now.Unix()
	result.Total = len(result.List)
	n.lastResult = result
	n.lastResultAt = time.Now()
	return result
}

// intervalOf 相对上次采样的间隔（无上一次时按最小采样间隔估算）
func (n *netSpeedCollector) intervalOf(now time.Time) time.Duration {
	if n.lastAt.IsZero() {
		return time.Duration(netSpeedIntervalMs) * time.Millisecond
	}
	return now.Sub(n.lastAt)
}

// available 检测 ss 命令是否可用（本机）
func (n *netSpeedCollector) available() bool {
	return strings.Compare(gcsexec.LookPath(`ss`), ``) != 0
}

// sample 执行 ss 并解析连接快照（命令失败返回空集合，不视为致命错误）
func (n *netSpeedCollector) sample() []speedConn {
	args := []string{`-tinop`, `state`, `established`}
	res := gcsexec.Run(ssTimeout, `ss`, args...)
	if res.Err != nil && strings.Compare(strings.TrimSpace(res.Output), ``) == 0 {
		return nil
	}
	return parseSSOutput(res.Output)
}
