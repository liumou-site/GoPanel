// scan_step.go 扫描执行体：并发扫描步骤与进度落库。
package virus

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"go.uber.org/zap"
)

// errScanAborted 引擎中途不可用时的遍历中断信号。
var errScanAborted = errors.New(`扫描中止`)

// scanStats 扫描期间的原子计数。
type scanStats struct {
	files       int64
	infected    int64
	quarantined int64
	skipped     int64
	bytes       int64
}

// scanStep 扫描步骤：目录遍历 + 固定并发 + 命中即处置。
func (s *Service) scanStep(scanID uint, target string, settings *virusdata.Setting, quarantine string) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		engine, err := s.resolveEngine(settings)
		if err != nil {
			return err
		}
		client, err := engine.Client(120 * time.Second)
		if err != nil {
			return err
		}
		scan, err := s.repo.ScanByID(scanID)
		if err != nil {
			return err
		}
		scan.Status = virusdata.ScanRunning
		scan.Started = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
		if err = s.repo.UpdateScan(scan); err != nil {
			return err
		}
		r.Logf(`引擎: %s（%s）`, engine.Address, engine.Mode)
		r.Logf(`目标: %s`, target)
		r.Logf(`限制: 单文件 %d MB，并发 %d，隔离 %s`, settings.MaxFileMB, settings.Concurrency, quarantine)

		stats := &scanStats{}
		limit := int64(settings.MaxFileMB) << 20
		workers := settings.Concurrency
		if workers < 1 {
			workers = defaultConc
		}
		quarantineOn := strings.Compare(quarantine, virusdata.FlagOn) == 0

		type job struct {
			path string
			size int64
		}
		totalFiles := countScanCandidates(ctx, target, limit)
		if totalFiles > 0 {
			r.Logf(`待扫描文件：%d 个`, totalFiles)
		}
		var processed atomic.Int64
		reportDone := func() {
			if totalFiles > 0 {
				r.SetStepProgress(int(processed.Add(1)), totalFiles)
			}
		}
		jobs := make(chan job, workers*2)
		var wg sync.WaitGroup
		var fatalMu sync.Mutex
		var fatalErr error
		setFatal := func(err error) {
			fatalMu.Lock()
			if fatalErr == nil {
				fatalErr = err
			}
			fatalMu.Unlock()
		}
		getFatal := func() error {
			fatalMu.Lock()
			defer fatalMu.Unlock()
			return fatalErr
		}
		var engineErrs int64

		worker := func() {
			defer wg.Done()
			for item := range jobs {
				if ctx.Err() != nil {
					reportDone()
					continue // 取消后继续排空，避免生产者阻塞
				}
				if getFatal() != nil {
					reportDone()
					continue // 引擎已判定不可用：排空剩余任务后退出
				}
				res, scanErr := client.ScanFile(ctx, item.path, item.size)
				if scanErr != nil {
					reportDone()
					if ctx.Err() != nil {
						continue
					}
					if errors.Is(scanErr, ErrEngineUnavailable) {
						if atomic.AddInt64(&engineErrs, 1) == 1 {
							setFatal(scanErr)
						}
						continue
					}
					r.Logf(`跳过（读取失败）: %s（%v）`, item.path, scanErr)
					atomic.AddInt64(&stats.skipped, 1)
					continue
				}
				atomic.AddInt64(&stats.files, 1)
				atomic.AddInt64(&stats.bytes, item.size)
				if !res.Infected {
					if n := atomic.LoadInt64(&stats.files); n%200 == 0 {
						r.Logf(`已扫描 %d 个文件，命中 %d`, n, atomic.LoadInt64(&stats.infected))
					}
					reportDone()
					continue
				}
				atomic.AddInt64(&stats.infected, 1)
				r.Logf(`发现威胁: %s → %s`, item.path, res.Signature)
				q := s.recordDetection(&detectionInput{
					ScanId:       scanID,
					Path:         item.path,
					Size:         item.size,
					Signature:    res.Signature,
					Source:       scan.Source,
					Settings:     settings,
					QuarantineOn: quarantineOn,
				})
				if q != nil {
					atomic.AddInt64(&stats.quarantined, 1)
					r.Logf(`已隔离: %s`, item.path)
				}
				reportDone()
			}
		}
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go worker()
		}

		walkErr := filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				atomic.AddInt64(&stats.skipped, 1)
				return nil //nolint:nilerr // 单个条目不可读不影响整棵树
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if getFatal() != nil {
				return errScanAborted
			}
			if d.IsDir() {
				for _, prefix := range excludedDirs() {
					if path == prefix {
						return fs.SkipDir
					}
				}
				if path == panelVirusDir() {
					return fs.SkipDir
				}
				return nil
			}
			info, statErr := d.Info()
			if statErr != nil {
				atomic.AddInt64(&stats.skipped, 1)
				return nil //nolint:nilerr
			}
			if !info.Mode().IsRegular() {
				atomic.AddInt64(&stats.skipped, 1) // 符号链接 / 设备 / socket 一律不碰
				return nil
			}
			if info.Size() > limit {
				atomic.AddInt64(&stats.skipped, 1)
				return nil
			}
			select {
			case jobs <- job{path: path, size: info.Size()}:
			case <-ctx.Done():
				return ctx.Err()
			}
			return nil
		})
		close(jobs)
		wg.Wait()

		if err := ctx.Err(); err != nil {
			scan.Status = virusdata.ScanCanceled
			scan.Message = `已被用户取消`
			scan.Finished = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
			s.applyStats(scan, stats)
			_ = s.repo.UpdateScan(scan)
			return err
		}
		if v := getFatal(); v != nil {
			scan.Status = virusdata.ScanFailed
			scan.Message = `引擎中断: ` + v.Error()
			scan.Finished = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
			s.applyStats(scan, stats)
			_ = s.repo.UpdateScan(scan)
			return v
		}
		if walkErr != nil && !errors.Is(walkErr, errScanAborted) {
			logger.Warn(`扫描遍历中断`, zap.String(`target`, target), zap.Error(walkErr))
		}
		scan.Status = virusdata.ScanDone
		scan.Finished = uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳为正
		s.applyStats(scan, stats)
		scan.Message = fmt.Sprintf(`扫描完成：%d 个文件，命中 %d，跳过 %d`, scan.Files, scan.Infected, scan.Skipped)
		if err := s.repo.UpdateScan(scan); err != nil {
			return err
		}
		r.Logf(`%s`, scan.Message)
		return nil
	}
}

// applyStats 把计数写回扫描记录。
func (s *Service) applyStats(scan *virusdata.Scan, stats *scanStats) {
	scan.Files = atomic.LoadInt64(&stats.files)
	scan.Infected = atomic.LoadInt64(&stats.infected)
	scan.Skipped = atomic.LoadInt64(&stats.skipped)
	scan.Quarantined = atomic.LoadInt64(&stats.quarantined)
	scan.Bytes = atomic.LoadInt64(&stats.bytes)
}
