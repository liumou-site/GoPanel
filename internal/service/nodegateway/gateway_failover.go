package nodegateway

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

var (
	// spoolMemoryThreshold 请求体驻内存的上限：面板 REST 载荷（小 JSON / 短文本）
	// 全部走内存快路径，零额外开销。
	spoolMemoryThreshold int64 = 8 << 20
	// spoolFallbackMaxBytes 允许经隧道重放的最大请求体（落临时文件）。
	spoolFallbackMaxBytes int64 = 1 << 30
)

// failoverSpool 一次 failover 请求体的重放缓冲（mem 与 file 二选一）。
type failoverSpool struct {
	buf      []byte // 内存副本（size ≤ spoolMemoryThreshold）
	path     string // 磁盘副本路径（> threshold 时）
	fileSize int64  // 磁盘副本字节数
	overflow bool   // 体量超过 spoolFallbackMaxBytes：直连重放照常，隧道兜底放弃
	closed   bool   // close 幂等标记
}

// spoolRequestBody 把请求体读进重放缓冲。第二个返回值是「隧道兜底资格」：
//   - 无请求体（GET 等）：资格保留（无需重放任何东西）；
//   - 体量已知且超过兜底上限：(nil, false) —— 不缓冲、流式直连、无兜底
//     （与旧行为一致，但不再把整个体量读进内存）；
//   - 其余：缓冲 + 资格保留；未知体量读到超过上限为止，此后只放弃兜底资格、
//     继续写盘，保证直连重放仍拿到完整请求体。
func spoolRequestBody(req *http.Request) (*failoverSpool, bool, error) {
	if req.Body == nil {
		return nil, true, nil
	}
	if req.ContentLength > spoolFallbackMaxBytes {
		return nil, false, nil
	}
	if req.ContentLength >= 0 && req.ContentLength <= spoolMemoryThreshold {
		buf, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, false, err
		}
		return &failoverSpool{buf: buf}, true, nil
	}
	// 体量大（或未知，chunked）：落临时文件。未知体量读到超限为止——超限后
	// 继续写盘保证直连重放拿到完整请求体，只是放弃兜底资格（overflow）。
	f, err := os.CreateTemp(``, `gopanel-failover-*.body`)
	if err != nil {
		return nil, false, err
	}
	spool := &failoverSpool{path: f.Name()}
	size, err := io.Copy(f, req.Body)
	if err != nil {
		_ = f.Close()
		spool.close()
		return nil, false, err
	}
	spool.fileSize = size
	if size > spoolFallbackMaxBytes {
		spool.overflow = true
	}
	// 超限后兜底资格取消（overflow），但直连重放仍从文件拿完整请求体。
	return spool, !spool.overflow, nil
}

// rewindRequest 把请求体重置为缓冲副本（换通道重放用）。file 副本每次重开
// 新句柄：直连尝试与隧道重放各自拿到独立的读游标，用完由传输层自行关闭。
func (s *failoverSpool) rewindRequest(req *http.Request) {
	if s == nil || req.Body == nil {
		return
	}
	if strings.Compare(s.path, ``) != 0 {
		req.Body = reopenBody(s.path)
		req.GetBody = func() (io.ReadCloser, error) { return os.Open(s.path) }
		req.ContentLength = s.fileSize
		return
	}
	req.Body = io.NopCloser(bytes.NewReader(s.buf))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(s.buf)), nil
	}
	req.ContentLength = int64(len(s.buf))
}

func reopenBody(path string) io.ReadCloser {
	// #nosec G304 -- path 来自 spoolRequestBody 的 os.CreateTemp（进程内生成的
	// 临时文件，生命周期由 close 管控），不含用户输入
	f, err := os.Open(path)
	if err != nil {
		// 缓冲文件在自己进程的临时目录里、生命周期由 close 管控，
		// 这里打不开只剩进程级异常，交一个空体让失败语义向上传递
		return io.NopCloser(bytes.NewReader(nil))
	}
	return f
}

// close 释放缓冲（关闭并删除临时文件，幂等）。
func (s *failoverSpool) close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	if strings.Compare(s.path, ``) != 0 {
		_ = os.Remove(s.path)
	}
}

// NewFailoverTransport 直连优先、隧道兜底的传输层：直连在网络层失败（不可达 /
// 拒绝 / 超时）且 fallback 可用时，同一请求改走隧道重试。请求体按体量分层缓冲
// 以便重放（小体量驻内存、大体量落临时文件，见 spoolMemoryThreshold）。
// fallback 为 nil 时退化为纯直连。onFallback 兜底发生时回调一次（留痕用，可 nil）。
func NewFailoverTransport(direct, fallback http.RoundTripper, onFallback func(directErr error)) http.RoundTripper {
	return &failoverTransport{direct: direct, fallback: fallback, onFallback: onFallback}
}

type failoverTransport struct {
	direct     http.RoundTripper
	fallback   http.RoundTripper
	onFallback func(directErr error)
}

// RoundTrip 直连先行；网络层失败且可兜底时经隧道重放同一请求。
// 节点已应答（任何 HTTP 响应）原样返回——是否换通道只看「到没到得了节点」。
func (t *failoverTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	spool, eligible, err := spoolRequestBody(req)
	if err != nil {
		return nil, err
	}
	if spool != nil {
		spool.rewindRequest(req)
		defer spool.close()
	}
	resp, err := t.direct.RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	if t.fallback == nil || !IsNetworkFailure(err) || !eligible {
		return nil, err
	}
	spool.rewindRequest(req)
	resp2, err2 := t.fallback.RoundTrip(req)
	if err2 != nil {
		return nil, fmt.Errorf(`直连 %v；隧道兜底 %v`, err, err2)
	}
	if t.onFallback != nil {
		t.onFallback(err)
	}
	return resp2, nil
}

// IsNetworkFailure 判断错误是否为网络层失败（不可达 / 连接被拒 / 超时）：
// 这类失败换通道重试有意义；节点已应答（哪怕 4xx / 5xx）不算。
