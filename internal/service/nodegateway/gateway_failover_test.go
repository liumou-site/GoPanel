package nodegateway

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestFailoverTransportLargeBodySpoolsToFileAndReplays 大请求体落临时文件重放：
// 超过内存阈值时直连失败仍能经隧道完整兜底（旧的 32MB 内存硬上限已取消），
// 且 RoundTrip 返回后临时文件必须清理干净。
func TestFailoverTransportLargeBodySpoolsToFileAndReplays(t *testing.T) {
	setSpoolLimits(t, 1<<10 /*内存 1KB*/, 1<<20 /*兜底上限 1MB*/)
	const payloadSize = 64 << 10 // 64KB：超过内存阈值 → 落盘
	payload := strings.Repeat(`A`, payloadSize)

	var gotBody string
	var gotLen int64
	tunnel := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		gotLen = r.ContentLength
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	directDown := failingRT(&net.OpError{Op: `dial`, Err: errors.New(`connection refused`)})

	before := countSpoolFiles(t)
	ft := NewFailoverTransport(directDown, tunnel, nil)
	req := httptest.NewRequest(http.MethodPost, `http://node/image/import`, strings.NewReader(payload))
	resp, err := ft.RoundTrip(req)
	after := countSpoolFiles(t)

	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("落盘重放应成功，实际 %v / %v", resp, err)
	}
	if strings.Compare(gotBody, payload) != 0 || gotLen != payloadSize {
		t.Fatalf("隧道重放应携带完整请求体：len=%d（期望 %d）", gotLen, payloadSize)
	}
	if before != after {
		t.Fatalf("临时文件应清理干净：before=%d after=%d", before, after)
	}
}

// TestFailoverTransportOversizeBodyStreamsDirectWithoutFallback 体量已知且超过
// 兜底上限的请求完全不缓冲、流式直连（旧实现会把整个体量读进内存再丢弃兜底）：
// 直连收到完整请求体，隧道不被触碰，直连错误原样返回。
func TestFailoverTransportOversizeBodyStreamsDirectWithoutFallback(t *testing.T) {
	setSpoolLimits(t, 1<<10, 1<<10) // 兜底上限 1KB
	payload := strings.Repeat(`B`, 4096)

	var directBody string
	tunnelTouched := false
	direct := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		directBody = string(b)
		return nil, &net.OpError{Op: `write`, Err: errors.New(`broken pipe`)}
	})
	tunnel := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		tunnelTouched = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})

	before := countSpoolFiles(t)
	ft := NewFailoverTransport(direct, tunnel, nil)
	req := httptest.NewRequest(http.MethodPost, `http://node/upload`, strings.NewReader(payload))
	_, err := ft.RoundTrip(req)
	after := countSpoolFiles(t)

	if err == nil {
		t.Fatal("超限请求直连失败应原样返回错误")
	}
	if tunnelTouched {
		t.Fatal("超过兜底上限的请求不应经隧道重放")
	}
	if strings.Compare(directBody, payload) != 0 {
		t.Fatalf("直连应收到完整流式请求体（不缓冲），实际 %d/%d 字节", len(directBody), len(payload))
	}
	if before != after {
		t.Fatalf("超限路径不应产生临时文件：before=%d after=%d", before, after)
	}
}

// TestFailoverTransportUnknownLengthOverflowNoFallback 长度未知的请求体（chunked）
// 落盘缓冲、直连重放完整；体量超出兜底上限时放弃兜底但直连不受影响。
func TestFailoverTransportUnknownLengthOverflowNoFallback(t *testing.T) {
	setSpoolLimits(t, 1<<10, 1<<10)
	payload := strings.Repeat(`C`, 8192)

	var directBody string
	tunnelTouched := false
	direct := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		directBody = string(b)
		return nil, &net.OpError{Op: `dial`, Err: errors.New(`connection refused`)}
	})
	tunnel := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		tunnelTouched = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})

	ft := NewFailoverTransport(direct, tunnel, nil)
	req := httptest.NewRequest(http.MethodPost, `http://node/upload`, io.NopCloser(strings.NewReader(payload)))
	req.ContentLength = -1 // 长度未知（chunked）
	_, err := ft.RoundTrip(req)

	if err == nil {
		t.Fatal("未知体量超限后直连失败应原样返回错误")
	}
	if tunnelTouched {
		t.Fatal("体量超出兜底上限不应经隧道重放")
	}
	if strings.Compare(directBody, payload) != 0 {
		t.Fatalf("直连重放应携带完整请求体，实际 %d/%d 字节", len(directBody), len(payload))
	}
}

// TestFailoverTransportBodylessRequestFallsBack 无请求体请求同样必须能兜底。
// 回归哨兵：曾把「是否缓冲」误用作「兜底资格」，导致无体请求（反向代理对空体
// GET 会把 Body 置 nil，而 httptest.NewRequest 默认给 http.NoBody —— 单测因此
// 全绿）在直连失败时全部丢失隧道兜底，由隧道集成测试抓出。
func TestFailoverTransportBodylessRequestFallsBack(t *testing.T) {
	directDown := failingRT(&net.OpError{Op: `dial`, Err: errors.New(`connection refused`)})
	tunnelOK := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	ft := NewFailoverTransport(directDown, tunnelOK, nil)
	req := httptest.NewRequest(http.MethodGet, `http://node/x`, nil)
	req.Body = nil // 反向代理对空体 GET 的真实形态
	resp, err := ft.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("无体请求直连失败应经隧道兜底，实际 %v / %v", resp, err)
	}
}
