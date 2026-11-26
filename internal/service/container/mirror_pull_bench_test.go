//go:build mirrorbench

// mirror_pull_bench_test.go 镜像拉取策略对比基准：串行兜底 vs 并行多站。
//
// 口径：同一个镜像，每种方式拉取前都先删除本地镜像，再计时。默认不参与
// go test —— 它真的会下载 500MB+ 镜像。运行方式：
//
//	MIRROR_BENCH_IMAGE=guacamole/guacd:latest \
//	go test -tags mirrorbench -run TestMirrorPullSerialVsParallel -v -timeout 3h ./internal/service/container/
//
// 候选站点来自本项目的加速源外部接口 https://status.anye.xyz/status/hub
// （解析见 mirror_sources.go）：只取「在线 + 可选 + 公开 + 非官方」的站点，
// 再用 docker manifest inspect 过滤掉实际取不到该镜像的站点，保证两种方式
// 面对的是同一份站点清单。
//
// ⚠️ 冷启动：docker rmi 只删镜像引用，未被引用的层仍会被下一次 pull 复用。
// 要拿到可信数据，请用独立 data-root 的隔离 daemon，并开启 MIRROR_BENCH_RESET=1
// （每轮前 docker system prune -a）：
//
//	dockerd --host unix:///tmp/mirror-bench/docker.sock \
//	  --data-root /tmp/mirror-bench/data --exec-root /tmp/mirror-bench/exec \
//	  --iptables=false --bridge=none &
//	DOCKER_HOST=unix:///tmp/mirror-bench/docker.sock MIRROR_BENCH_RESET=1 ...
//
// 两种方式：
//
//	serial   按站点顺序逐个 docker pull，首个成功即停（串行兜底）
//	parallel 同时向所有站点发起 docker pull，首个成功即取消其余（多站竞速）
package container

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	benchDefaultImage      = `guacamole/guacd:latest`
	benchDefaultMirrors    = 12
	benchDefaultTimeout    = 3 * time.Minute
	benchManifestProbeTime = 30 * time.Second
	// benchSettleAfterRun 一轮结束后等待 daemon 侧被取消的拉取收尾，再进入下一轮
	benchSettleAfterRun = 8 * time.Second
)

// benchConfig 基准参数（全部可用环境变量覆盖）。
type benchConfig struct {
	image   string        // 目标镜像引用
	hosts   []string      // 候选站点主机[:端口]
	rounds  int           // 每种方式跑几轮（奇偶轮交换顺序，抵消缓存/网络漂移）
	timeout time.Duration // 单次 docker pull 超时
	keep    bool          // 结束后保留镜像
	reset   bool          // 每轮前 docker system prune -a（仅隔离 daemon 可开）
}

// benchAttempt 单个站点的一次拉取尝试。
type benchAttempt struct {
	host    string
	elapsed time.Duration
	err     error
}

// benchRun 一种方式的一轮完整结果。
type benchRun struct {
	mode      string
	round     int
	elapsed   time.Duration // 从开始到首次成功（含失败站点的耗时）
	winner    string        // 成功站点（空 = 全部失败）
	winnerRef string        // 成功站点落地的镜像引用
	attempts  []benchAttempt
	size      int64 // 镜像解压后大小（docker image inspect .Size，仅供参考）
}

// TestMirrorPullSerialVsParallel 对比串行兜底与并行多站的拉取耗时。
func TestMirrorPullSerialVsParallel(t *testing.T) {
	cfg := loadBenchConfig(t)
	hosts := benchHosts(t, cfg, benchDefaultMirrors)
	if len(hosts) == 0 {
		t.Fatalf(`没有可用候选站点（检查网络或 MIRROR_BENCH_HOSTS）`)
	}
	servable := benchServableHosts(t, cfg.image, hosts)
	if len(servable) == 0 {
		t.Fatalf(`候选站点均无法获取镜像 %s（%v）`, cfg.image, hosts)
	}
	cfg.hosts = servable
	t.Logf(`镜像 %s，候选站点 %d 个：%v`, cfg.image, len(cfg.hosts), cfg.hosts)
	t.Logf(`Docker 存储：%s`, dockerStorageDriver())
	if cfg.reset {
		host := envOr(`DOCKER_HOST`, `unix:///var/run/docker.sock`)
		if !envBool(`MIRROR_BENCH_ALLOW_SHARED`) && !strings.Contains(host, `mirror-bench`) {
			t.Fatalf(`MIRROR_BENCH_RESET 会清空整个 daemon（%s），请指向隔离 daemon（socket 路径含 mirror-bench），或显式设置 MIRROR_BENCH_ALLOW_SHARED=1`, host)
		}
		t.Logf(`重置模式：每轮前 docker system prune -a（DOCKER_HOST=%s）`, host)
	}

	initial := imageIDSet()
	var runs []benchRun
	for round := 1; round <= cfg.rounds; round++ {
		modes := []string{`serial`, `parallel`}
		if round%2 == 0 {
			modes = []string{`parallel`, `serial`}
		}
		for _, mode := range modes {
			before := imageIDSet()
			if cfg.reset {
				// 隔离 daemon 下用 prune 彻底清空镜像与层（docker rmi 会保留
				// 未被引用的层，下一轮会命中缓存，数据不可比）
				pruneDaemon(t)
			} else {
				removeBenchImages(t, cfg)
			}
			run := executeBenchRun(t, cfg, mode, round)
			if cfg.reset {
				// 胜出后其余站点被取消，但 daemon 侧可能仍在收尾；立刻 prune
				// 会出现「删了又被写回」，下一轮就不是冷启动
				time.Sleep(benchSettleAfterRun)
			}
			if !cfg.reset {
				// 被 kill 的并行站点可能留下无标签的中间镜像：按 ID 差集清掉，
				// 否则下一轮会命中它们的层缓存，测得的时间不再可比
				removeNewImages(t, before)
			}
			runs = append(runs, run)
			logBenchRun(t, cfg, run)
		}
	}
	if !cfg.keep {
		removeBenchImages(t, cfg)
		removeNewImages(t, initial)
	}
	benchSummary(t, cfg, runs)
}

// executeBenchRun 执行一轮指定方式（调用方负责先删除镜像）。
func executeBenchRun(t *testing.T, cfg benchConfig, mode string, round int) benchRun {
	var run benchRun
	if mode == `serial` {
		run = runSerialPull(cfg)
	} else {
		run = runParallelPull(cfg)
	}
	run.round = round
	if run.winnerRef != `` {
		run.size = imageSizeBytes(run.winnerRef)
	}
	return run
}

// runSerialPull 串行兜底：按站点顺序尝试，首个成功即停。
func runSerialPull(cfg benchConfig) benchRun {
	run := benchRun{mode: `serial`}
	start := time.Now()
	for _, host := range cfg.hosts {
		ref := benchImageRef(host, cfg.image)
		elapsed, err := dockerPull(context.Background(), ref, cfg.timeout)
		run.attempts = append(run.attempts, benchAttempt{host: host, elapsed: elapsed, err: err})
		if err == nil {
			run.winner, run.winnerRef = host, ref
			break
		}
	}
	run.elapsed = time.Since(start)
	return run
}

// runParallelPull 并行多站：所有站点同时拉，首个成功立即取消其余。
func runParallelPull(cfg benchConfig) benchRun {
	run := benchRun{mode: `parallel`}
	start := time.Now()
	base, cancel := context.WithCancel(context.Background())
	defer cancel()

	type result struct {
		host    string
		ref     string
		elapsed time.Duration
		err     error
	}
	ch := make(chan result, len(cfg.hosts))
	var wg sync.WaitGroup
	for _, host := range cfg.hosts {
		wg.Add(1)
		go func(host string) {
			defer wg.Done()
			ref := benchImageRef(host, cfg.image)
			elapsed, err := dockerPull(base, ref, cfg.timeout)
			ch <- result{host: host, ref: ref, elapsed: elapsed, err: err}
		}(host)
	}
	go func() { wg.Wait(); close(ch) }()

	for r := range ch {
		run.attempts = append(run.attempts, benchAttempt{host: r.host, elapsed: r.elapsed, err: r.err})
		if r.err == nil && run.winner == `` {
			run.winner, run.winnerRef = r.host, r.ref
			run.elapsed = time.Since(start)
			cancel() // 首个成功：其余站点不再需要
		}
	}
	if run.elapsed == 0 {
		run.elapsed = time.Since(start)
	}
	return run
}

// dockerPull 执行一次 docker pull，返回耗时；超时/失败时错误里带引擎输出尾部。
func dockerPull(parent context.Context, ref string, timeout time.Duration) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	start := time.Now()
	out, err := exec.CommandContext(ctx, `docker`, `pull`, ref).CombinedOutput()
	elapsed := time.Since(start)
	if err != nil {
		return elapsed, fmt.Errorf(`%w: %s`, err, tailLines(string(out), 3))
	}
	return elapsed, nil
}

// loadBenchConfig 读取基准参数。
func loadBenchConfig(t *testing.T) benchConfig {
	cfg := benchConfig{
		image:   envOr(`MIRROR_BENCH_IMAGE`, benchDefaultImage),
		rounds:  1,
		timeout: benchDefaultTimeout,
		keep:    envBool(`MIRROR_BENCH_KEEP`),
		reset:   envBool(`MIRROR_BENCH_RESET`),
	}
	if v := envInt(`MIRROR_BENCH_ROUNDS`); v > 0 {
		cfg.rounds = v
	}
	if v := envDuration(`MIRROR_BENCH_TIMEOUT`); v > 0 {
		cfg.timeout = v
	}
	if raw := strings.TrimSpace(os.Getenv(`MIRROR_BENCH_HOSTS`)); raw != `` {
		cfg.hosts = splitHosts(raw)
	}
	return cfg
}

// benchHosts 候选站点：环境变量优先，否则取加速源接口里公开可选的在线站点。
func benchHosts(t *testing.T, cfg benchConfig, max int) []string {
	if len(cfg.hosts) > 0 {
		return dedupeHosts(cfg.hosts)
	}
	fetch := fetchMirrorSourcesRemote()
	if fetch.Err != nil {
		t.Fatalf(`获取加速源失败：%v`, fetch.Err)
	}
	return dedupeHosts(autoMirrorSitesFrom(fetch.Items, max))
}

// benchServableHosts 过滤出真正能取到目标镜像的站点（manifest 探测，不下载层）。
func benchServableHosts(t *testing.T, image string, hosts []string) []string {
	ok := make(map[string]bool, len(hosts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, host := range hosts {
		wg.Add(1)
		go func(host string) {
			defer wg.Done()
			ref := benchImageRef(host, image)
			ctx, cancel := context.WithTimeout(context.Background(), benchManifestProbeTime)
			defer cancel()
			err := exec.CommandContext(ctx, `docker`, `manifest`, `inspect`, ref).Run()
			if err != nil {
				t.Logf(`跳过 %s（manifest 不可用）：%v`, host, err)
				return
			}
			mu.Lock()
			ok[host] = true
			mu.Unlock()
		}(host)
	}
	wg.Wait()
	out := make([]string, 0, len(hosts))
	for _, host := range hosts { // 保留加速源顺序
		if ok[host] {
			out = append(out, host)
		}
	}
	return out
}

// benchImageRef 复用项目镜像站拼接规则，保证与实际拉取口径一致。
func benchImageRef(host, image string) string {
	ref, ok := mirrorImageRef(host, image)
	if !ok {
		// 非 Docker Hub 镜像拼接不适用；回退为「站点/引用」，便于对比实验
		return host + `/` + strings.TrimPrefix(image, `/`)
	}
	return ref
}

// removeBenchImages 删除本基准涉及的镜像（正式引用 + 各站点引用 + 镜像 ID），
// 使下一次拉取从冷启动开始。
func removeBenchImages(t *testing.T, cfg benchConfig) {
	refs := []string{cfg.image}
	for _, host := range cfg.hosts {
		refs = append(refs, benchImageRef(host, cfg.image))
	}
	ids := make(map[string]bool)
	for _, ref := range refs {
		if id := imageID(ref); id != `` {
			ids[id] = true
		}
	}
	for _, ref := range refs {
		_ = exec.Command(`docker`, `rmi`, `-f`, ref).Run()
	}
	for id := range ids {
		_ = exec.Command(`docker`, `rmi`, `-f`, id).Run()
	}
	if id := imageID(cfg.image); id != `` {
		t.Logf(`⚠ 删除后镜像仍存在（id=%s），本次冷启动可能不彻底`, id)
	}
}

// benchSummary 打印汇总（按方式求平均）。
func benchSummary(t *testing.T, cfg benchConfig, runs []benchRun) {
	t.Logf("\n=== 汇总（镜像 %s，站点 %d 个）===", cfg.image, len(cfg.hosts))
	byMode := map[string][]benchRun{}
	for _, run := range runs {
		byMode[run.mode] = append(byMode[run.mode], run)
	}
	for _, mode := range []string{`serial`, `parallel`} {
		group := byMode[mode]
		if len(group) == 0 {
			continue
		}
		var total time.Duration
		var speed float64
		failed := 0
		for _, run := range group {
			total += run.elapsed
			if run.winner == `` {
				failed++
				continue
			}
			if run.size > 0 && run.elapsed > 0 {
				speed += float64(run.size) / run.elapsed.Seconds() / 1024 / 1024
			}
		}
		avg := total / time.Duration(len(group))
		t.Logf(`%-9s 平均耗时 %-10s 平均解压吞吐 %6.1f MB/s 失败 %d/%d`,
			mode, avg.Round(time.Millisecond), speed/float64(len(group)), failed, len(group))
	}
	serial, parallel := byMode[`serial`], byMode[`parallel`]
	if len(serial) > 0 && len(parallel) > 0 {
		ratio := float64(avgDuration(parallel)) / float64(avgDuration(serial))
		t.Logf(`并行/串行 耗时比 = %.2f（<1 表示并行更快，提速 %.1f%%）`, ratio, (1-ratio)*100)
	}
}

// logBenchRun 打印单轮明细：总耗时 + 每个站点的尝试情况。
func logBenchRun(t *testing.T, cfg benchConfig, run benchRun) {
	winner := run.winner
	if winner == `` {
		winner = `全部失败`
	}
	t.Logf(`[第 %d 轮][%s] 耗时 %s，成功站点 %s，镜像 %.1f MB`,
		run.round, run.mode, run.elapsed.Round(time.Millisecond), winner, float64(run.size)/1024/1024)
	sort.Slice(run.attempts, func(i, j int) bool { return run.attempts[i].elapsed < run.attempts[j].elapsed })
	for _, a := range run.attempts {
		status := `成功`
		if a.err != nil {
			status = `失败: ` + a.err.Error()
		}
		t.Logf(`  - %-28s %-10s %s`, a.host, a.elapsed.Round(time.Millisecond), status)
	}
}
