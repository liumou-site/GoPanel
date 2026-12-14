// image_scan_task.go 镜像漏洞扫描（Trivy）后台任务。
//
// 扫描依赖宿主机上的 trivy 二进制：能读本地 Docker 兼容引擎里的镜像层，
// 输出 JSON 报告。这里不把整份报告塞进任务日志，而是解析成计数与重点
// 漏洞摘要写进任务结果；完整报告保留在任务日志的路径提示里，便于排查。
//
// 远程引擎暂不支持：trivy 通过 DOCKER_HOST 访问引擎，远程 TLS / SSH
// 隧道需要额外的证书或隧道进程，等远程引擎安全接入完成后再放开。
package container

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// trivyBinary 扫描器命令名（能力矩阵通过 exec.LookPath 判断是否可用）。
const trivyBinary = `trivy`

// maxScanFindings 任务结果里保留的重点漏洞条数。
const maxScanFindings = 50

// imageScanStepContext 扫描任务共享入参。
type imageScanStepContext struct {
	svc      *Service
	options  containerdata.ImageScanOptions
	endpoint string
}

// ScanImageTask 校验入参并创建镜像漏洞扫描后台任务。
func (s *Service) ScanImageTask(options containerdata.ImageScanOptions) (string, error) {
	normalized, err := normalizeImageScanOptions(options)
	if err != nil {
		return ``, err
	}
	target, err := resolveEngineTarget(normalized.Endpoint)
	if err != nil {
		return ``, err
	}
	if _, err := exec.LookPath(trivyBinary); err != nil {
		return ``, errors.New(`未安装 trivy 镜像扫描器，请先在宿主机安装后重试`)
	}
	if capability, cerr := s.EngineCapabilities(target.Kind, target.Endpoint); cerr != nil {
		return ``, cerr
	} else if f, ok := capability.Features[containerdata.CapImageScan]; !ok || !f.Enabled {
		reason := `当前引擎不支持镜像漏洞扫描`
		if f.Reason != `` {
			reason = f.Reason
		}
		return ``, errors.New(reason)
	}
	if !isLocalEngineEndpoint(target.Endpoint) {
		return ``, errors.New(`远程引擎暂不支持漏洞扫描，请先完善远程 TLS / SSH 接入`)
	}
	tc := &imageScanStepContext{svc: s, options: normalized, endpoint: target.Endpoint}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateImageScan,
		Name:         fmt.Sprintf(`扫描镜像 [%s]`, normalized.Image),
		ResourceUuid: target.Endpoint + `#scan#` + normalized.Image,
	}, tasksvc.Step{Name: `漏洞扫描`, Fn: tc.stepScan})
}

func normalizeImageScanOptions(options containerdata.ImageScanOptions) (containerdata.ImageScanOptions, error) {
	image := strings.TrimSpace(options.Image)
	if image == `` {
		return options, errors.New(`镜像引用不能为空`)
	}
	if len(image) > 255 {
		return options, errors.New(`镜像引用过长`)
	}
	if strings.Contains(image, `://`) || strings.ContainsAny(image, " \t\r\n\"'\\`$&|;<>()[]{}!^*") {
		return options, fmt.Errorf(`镜像引用含非法字符: %s`, image)
	}
	options.Image = image

	severities := make([]string, 0, len(options.Severities))
	for _, raw := range options.Severities {
		sev := strings.ToUpper(strings.TrimSpace(raw))
		switch sev {
		case `CRITICAL`, `HIGH`, `MEDIUM`, `LOW`, `UNKNOWN`:
			severities = append(severities, sev)
		default:
			return options, fmt.Errorf(`不支持的漏洞等级: %s`, raw)
		}
	}
	if len(severities) == 0 {
		severities = []string{`CRITICAL`, `HIGH`, `MEDIUM`}
	}
	options.Severities = severities
	options.Endpoint = strings.TrimSpace(options.Endpoint)
	return options, nil
}

// isLocalEngineEndpoint 只有本机 unix socket 或空端点允许 trivy 直接访问。
func isLocalEngineEndpoint(endpoint string) bool {
	clean := strings.TrimSpace(endpoint)
	return clean == `` || strings.HasPrefix(clean, `unix://`)
}

// trivyReport Trivy JSON 报告的最小字段集。
type trivyReport struct {
	Results []trivyResult `json:"Results"`
}

type trivyResult struct {
	Target          string               `json:"Target"`
	Class           string               `json:"Class"`
	Type            string               `json:"Type"`
	Vulnerabilities []trivyVulnerability `json:"Vulnerabilities"`
}

type trivyVulnerability struct {
	VulnerabilityID  string `json:"VulnerabilityID"`
	Severity         string `json:"Severity"`
	PkgName          string `json:"PkgName"`
	InstalledVersion string `json:"InstalledVersion"`
	FixedVersion     string `json:"FixedVersion"`
	Title            string `json:"Title"`
	PrimaryURL       string `json:"PrimaryURL"`
}

func (tc *imageScanStepContext) stepScan(ctx context.Context, r *tasksvc.Runner) error {
	report, err := os.CreateTemp("", "gopanel-trivy-*.json")
	if err != nil {
		return fmt.Errorf(`创建扫描报告临时文件失败: %w`, err)
	}
	reportPath := report.Name()
	defer func() { _ = os.Remove(reportPath) }()

	stderr := &limitedBuffer{limit: 64 << 10}
	args := []string{
		`image`, `--format`, `json`, `--quiet`,
		`--scanners`, `vuln`,
		`--severity`, strings.Join(tc.options.Severities, `,`),
		tc.options.Image,
	}
	r.Command(fmt.Sprintf(`%s %s`, trivyBinary, strings.Join(args, ` `)))
	cmd := exec.CommandContext(ctx, trivyBinary, args...) // #nosec G204 -- trivyBinary 来自 LookPath 固定可执行文件，args 为固定参数与已校验镜像名
	cmd.Stdout = report
	cmd.Stderr = stderr
	cmd.Env = append(os.Environ(), `DOCKER_HOST=`+tc.endpoint)
	if err := cmd.Run(); err != nil {
		_ = report.Close()
		tail := strings.TrimSpace(stderr.String())
		if tail != `` {
			return fmt.Errorf(`漏洞扫描失败: %v（%s）`, err, tail)
		}
		return fmt.Errorf(`漏洞扫描失败: %w`, err)
	}
	if err := report.Close(); err != nil {
		return fmt.Errorf(`关闭扫描报告失败: %w`, err)
	}

	data, err := os.ReadFile(reportPath) // #nosec G304 -- reportPath 为本任务创建的临时报告文件
	if err != nil {
		return fmt.Errorf(`读取扫描报告失败: %w`, err)
	}
	var parsed trivyReport
	if err := json.Unmarshal(data, &parsed); err != nil {
		return fmt.Errorf(`解析扫描报告失败: %w`, err)
	}
	summary := summarizeTrivyReport(tc.options.Image, &parsed)
	r.Logf(`扫描完成：严重 %d / 高危 %d / 中危 %d / 低危 %d / 未知 %d，共 %d 条`,
		summary.Critical, summary.High, summary.Medium, summary.Low, summary.Unknown, summary.Total)
	for _, finding := range summary.TopFindings[:minInt(len(summary.TopFindings), 10)] {
		r.Logf(`• [%s] %s %s@%s（修复版本：%s）`,
			finding.Severity, finding.ID, finding.Package, finding.Version, emptyAsDash(finding.Fixed))
	}
	if summary.Truncated {
		r.Logf(`仅展示严重 / 高危优先级最高的前 %d 条，完整报告请在宿主机用 trivy 重新生成`, maxScanFindings)
	}
	r.SetResult(`镜像 %s 扫描完成：严重 %d，高危 %d，中危 %d，低危 %d，未知 %d`,
		tc.options.Image, summary.Critical, summary.High, summary.Medium, summary.Low, summary.Unknown)
	return nil
}

// summarizeTrivyReport 统计各等级漏洞，并按严重度保留重点条目。
func summarizeTrivyReport(image string, report *trivyReport) containerdata.ImageScanSummary {
	summary := containerdata.ImageScanSummary{Image: image, Scanner: `trivy`}
	all := make([]containerdata.ImageFinding, 0)
	for _, result := range report.Results {
		for _, vuln := range result.Vulnerabilities {
			finding := containerdata.ImageFinding{
				ID:         vuln.VulnerabilityID,
				Severity:   strings.ToUpper(vuln.Severity),
				Package:    vuln.PkgName,
				Version:    vuln.InstalledVersion,
				Fixed:      vuln.FixedVersion,
				Title:      vuln.Title,
				PrimaryURL: vuln.PrimaryURL,
			}
			switch finding.Severity {
			case `CRITICAL`:
				summary.Critical++
			case `HIGH`:
				summary.High++
			case `MEDIUM`:
				summary.Medium++
			case `LOW`:
				summary.Low++
			default:
				summary.Unknown++
			}
			summary.Total++
			all = append(all, finding)
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		return severityRank(all[i].Severity) > severityRank(all[j].Severity)
	})
	if len(all) > maxScanFindings {
		all = all[:maxScanFindings]
		summary.Truncated = true
	}
	summary.TopFindings = all
	return summary
}

func severityRank(severity string) int {
	switch strings.ToUpper(severity) {
	case `CRITICAL`:
		return 5
	case `HIGH`:
		return 4
	case `MEDIUM`:
		return 3
	case `LOW`:
		return 2
	default:
		return 1
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func emptyAsDash(value string) string {
	if strings.TrimSpace(value) == `` {
		return `-`
	}
	return value
}

// limitedBuffer 限制 stderr 体积，只保留末尾内容。
type limitedBuffer struct {
	limit int
	buf   bytes.Buffer
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.buf.Write(p)
	if b.buf.Len() > b.limit {
		data := b.buf.Bytes()
		b.buf.Reset()
		b.buf.Write(data[len(data)-b.limit:])
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string { return b.buf.String() }
