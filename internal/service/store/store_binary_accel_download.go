// store_binary_accel_download.go 二进制应用的 GitHub 加速下载。
//
// 只对 GitHub release 源生效：先用 API 取权威资产直链，再按测速排名尝试镜像，
// 每个候选下载到独立 .part 文件，成功后原子替换 archive.tar.gz；全部失败回落直连。
// 非 GitHub URL 与其它类型的应用完全走原有下载路径。
package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

const accelMaxMirrorAttempts = 3

// storeBinaryDownloadAccelerated 解析资产 → 排名镜像 → 下载/校验/原子替换 → 直连兜底。
func storeBinaryDownloadAccelerated(ctx context.Context, p accelDownloadParams) (string, error) {
	fileName := p.FileName
	if strings.Compare(fileName, ``) == 0 {
		fileName = `archive.tar.gz`
	}
	archive := filepath.Join(p.WorkDir, fileName)
	asset := resolveGitHubAssetURL(ctx, githubAssetRequest{RawURL: p.RawURL, Token: storeGitHubToken()})
	target := asset.URL
	if asset.Resolved && p.Runner != nil {
		p.Runner.Logf(`GitHub Release 资产已解析：%s`, githubDownloadHost(target))
	}
	candidates := githubDownloadCandidates(ctx, target, p.Config)
	if len(candidates) == 0 {
		return storeBinaryDownloadDirect(storeDownloadParams{
			Ctx: ctx, Runner: p.Runner, WorkDir: p.WorkDir, URL: target, FileName: fileName,
		})
	}
	if p.Config.RaceDownload && len(candidates) > 1 {
		return storeBinaryDownloadRace(accelRaceParams{
			Ctx: ctx, Base: p, Archive: archive, Candidates: candidates[:2], Digest: asset.Digest,
		})
	}
	for _, candidate := range candidates {
		got, err := storeBinaryDownloadTry(accelTryParams{
			Ctx: ctx, Base: p, Archive: archive, Candidate: candidate, Digest: asset.Digest,
		})
		if err == nil {
			GithubSiteRecover(githubCandidatePrefix(candidate))
			return got, nil
		}
		GithubSiteRecordFailure(githubCandidatePrefix(candidate))
		if p.Runner != nil {
			p.Runner.Logf(`GitHub 加速节点失败（%s）：%s`, githubDownloadHost(candidate), err.Error())
		}
	}
	return archive, fmt.Errorf(`GitHub 加速节点均失败，直连也未成功`)
}

// githubDownloadCandidates 把可达镜像排在前、直连放最后；最多尝试 3 个镜像。
func githubDownloadCandidates(ctx context.Context, target string, cfg settingsstore.GithubAccelSettings) []string {
	probes := rankedGithubMirrors(ctx, target, cfg)
	out := make([]string, 0, accelMaxMirrorAttempts+1)
	for _, probe := range probes {
		if !probe.Reachable {
			continue
		}
		out = append(out, strings.TrimRight(probe.Prefix, `/`)+`/`+strings.TrimLeft(target, `/`))
		if len(out) >= accelMaxMirrorAttempts {
			break
		}
	}
	return filterAvailableGithubCandidates(append(out, target))
}

// storeBinaryDownloadTry 单候选下载到临时文件，校验后原子替换；失败必清理。
func storeBinaryDownloadTry(p accelTryParams) (string, error) {
	tmp, err := os.CreateTemp(p.Base.WorkDir, `.github-accel-*.part`)
	if err != nil {
		return p.Archive, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	if err = downloadToPath(downloadPathParams{
		Ctx: p.Ctx, Runner: p.Base.Runner, Dest: tmpPath, URL: p.Candidate,
		Timeout: p.Base.Config.DownloadTimeoutSeconds,
	}); err != nil {
		_ = os.Remove(tmpPath)
		return p.Archive, err
	}
	if err = verifyGithubDownload(p.Ctx, p.Base, tmpPath, p.Digest); err != nil {
		_ = os.Remove(tmpPath)
		return p.Archive, err
	}
	if err = os.Rename(tmpPath, p.Archive); err != nil {
		_ = os.Remove(tmpPath)
		return p.Archive, err
	}
	return p.Archive, nil
}

// storeBinaryDownloadRace 同时尝试前两个候选，先完成且校验通过者胜出。
// 任务 Runner.Exec 有全局串行锁，因此竞速分支直接走 exec.CommandContext。
func storeBinaryDownloadRace(p accelRaceParams) (string, error) {
	raceCtx, cancel := context.WithCancel(p.Ctx)
	defer cancel()
	type attempt struct {
		candidate string
		path      string
		err       error
	}
	results := make(chan attempt, len(p.Candidates))
	for _, candidate := range p.Candidates {
		go func(item string) {
			tmp, err := os.CreateTemp(p.Base.WorkDir, `.github-race-*.part`)
			if err != nil {
				results <- attempt{candidate: item, err: err}
				return
			}
			tmpPath := tmp.Name()
			_ = tmp.Close()
			err = downloadToPath(downloadPathParams{
				Ctx: raceCtx, Dest: tmpPath, URL: item,
				Timeout: p.Base.Config.DownloadTimeoutSeconds,
			})
			if err == nil {
				err = verifyGithubDownload(raceCtx, p.Base, tmpPath, p.Digest)
			}
			if err != nil {
				_ = os.Remove(tmpPath)
			}
			results <- attempt{candidate: item, path: tmpPath, err: err}
		}(candidate)
	}
	var lastErr error
	for consumed := 0; consumed < len(p.Candidates); consumed++ {
		got := <-results
		if got.err != nil {
			lastErr = got.err
			GithubSiteRecordFailure(githubCandidatePrefix(got.candidate))
			continue
		}
		cancel()
		for i := consumed + 1; i < len(p.Candidates); i++ {
			loser := <-results
			if loser.err != nil {
				GithubSiteRecordFailure(githubCandidatePrefix(loser.candidate))
			}
			if loser.err != nil || strings.Compare(loser.path, got.path) != 0 {
				_ = os.Remove(loser.path)
			}
		}
		GithubSiteRecover(githubCandidatePrefix(got.candidate))
		if err := os.Rename(got.path, p.Archive); err != nil {
			_ = os.Remove(got.path)
			return p.Archive, err
		}
		return p.Archive, nil
	}
	if lastErr == nil {
		lastErr = errors.New(`竞速下载未返回结果`)
	}
	return p.Archive, lastErr
}

// verifyGithubDownload 校验 API 摘要（若有）；tar.gz 额外做归档结构预检，
// deb / rpm 是二进制包，不做 tar 结构校验（包管理器自身会验证格式）。
func verifyGithubDownload(ctx context.Context, p accelDownloadParams, tmpPath, digest string) error {
	if strings.Compare(digest, ``) != 0 {
		sum, err := fileSHA256(tmpPath)
		if err != nil {
			return err
		}
		if !strings.EqualFold(sum, digest) {
			return fmt.Errorf(`摘要不匹配：期望 %s，实际 %s`, digest, sum)
		}
	}
	if p.Runner == nil || !strings.HasSuffix(strings.ToLower(p.FileName), `.tar.gz`) {
		return nil
	}
	return storeBinaryArchiveSafe(ctx, p.Runner, p.WorkDir, tmpPath)
}

// fileSHA256 计算本地文件摘要（只读取已完成下载的临时文件）。
func fileSHA256(path string) (string, error) {
	file, err := os.Open(path) // #nosec G304 -- 路径由 os.CreateTemp 在应用工作目录内生成
	if err != nil {
		return ``, err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return ``, err
	}
	return fmt.Sprintf(`%x`, hash.Sum(nil)), nil
}

// downloadToPath 用 curl/wget 下载到指定路径；runner 为空时直接执行命令（竞速分支）。
func downloadToPath(p downloadPathParams) error {
	var tool string
	if strings.Compare(gcsexec.LookPath(`curl`), ``) != 0 {
		tool = `curl`
	} else if strings.Compare(gcsexec.LookPath(`wget`), ``) != 0 {
		tool = `wget`
	} else {
		return errors.New(`宿主环境缺少 curl / wget，无法下载归档`)
	}
	args := accelDownloadArgs(tool, p.URL, p.Dest, p.Timeout)
	if p.Runner != nil {
		res := p.Runner.Exec(p.Ctx, p.Timeout, args[0], args[1:]...)
		if res.Err != nil {
			return fmt.Errorf(`%s 失败: %s`, tool, firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
		}
		return nil
	}
	cmd := exec.CommandContext(p.Ctx, args[0], args[1:]...) // #nosec G204 -- 工具名固定为 curl/wget，参数由本函数组装
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf(`%s 失败: %s`, tool, firstNonEmpty(strings.TrimSpace(string(out)), err.Error()))
	}
	return nil
}

// accelDownloadArgs 组装 curl/wget 参数，超时与代理口径和原下载保持一致。
func accelDownloadArgs(tool, url, dest string, timeout int) []string {
	args := []string{tool}
	if strings.Compare(tool, `curl`) == 0 {
		args = append(args, `-fsSL`, `--connect-timeout`, `30`, `--max-time`, fmt.Sprintf(`%d`, timeout))
		args = append(args, storeProxyArgs(`curl`)...)
		return append(args, `-o`, dest, url)
	}
	args = append(args, `-q`, `-T`, `30`)
	args = append(args, storeProxyArgs(`wget`)...)
	return append(args, `-O`, dest, url)
}

// githubDownloadHost 只取主机名用于日志，避免把查询串或凭据写进任务日志。
func githubDownloadHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return `unknown`
	}
	return parsed.Host
}
