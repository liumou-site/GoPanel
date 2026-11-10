// transport.go 把一条隧道实现为 http.RoundTripper：主节点网关（nodegateway）
// 与节点通讯层（hostnode agentGet/agentPost）用它把 HTTP 请求装进隧道帧发出。
//
// 与标准 http.Transport 的差异：URL 的 scheme/host 不起寻址作用（隧道身份在
// 建立时锁定），Path/RawQuery/Method/Header/Body 才是转发语义。
package nodetunnel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// Transport 隧道 HTTP 传输（一次一个节点）。
type Transport struct {
	conn *Conn
	// Timeout 单次请求的总预算（0 表示由调用方 context 决定）。
	Timeout time.Duration
}

// NewTransport 创建隧道传输。
func NewTransport(conn *Conn) *Transport {
	return &Transport{conn: conn}
}

// RoundTrip 把请求经隧道发出并回收响应。
func (t *Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	// GET 等无请求体时 r.Body 为 nil（ReverseProxy 不会为无体请求构造空 reader）
	var body []byte
	if r.Body != nil {
		var err error
		if body, err = io.ReadAll(r.Body); err != nil {
			return nil, err
		}
	}
	ctx := r.Context()
	if t.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, t.Timeout)
		defer cancel()
	}
	resp, err := t.conn.RoundTrip(ctx, &nd.Req{
		Method:  r.Method,
		Path:    r.URL.Path,
		Query:   r.URL.RawQuery,
		Headers: flatHeaders(r.Header),
		Body:    body,
	})
	if err != nil {
		return nil, err
	}
	return toHTTPResponse(resp, r), nil
}

// toHTTPResponse 把隧道响应帧转成 http.Response（供 httputil.ReverseProxy 与
// 调用方直接消费）。响应头缺省 Content-Type 时保持空置，由下游自行决定。
func toHTTPResponse(resp *nd.Resp, req *http.Request) *http.Response {
	if resp == nil {
		return &http.Response{
			StatusCode: http.StatusBadGateway,
			Status:     fmt.Sprintf("%d %s", http.StatusBadGateway, http.StatusText(http.StatusBadGateway)),
			Proto:      `HTTP/1.1`, ProtoMajor: 1, ProtoMinor: 1,
			Header:  http.Header{},
			Body:    io.NopCloser(bytes.NewReader(nil)),
			Request: req,
		}
	}
	code := resp.Code
	if code == 0 {
		code = http.StatusOK
	}
	hdr := http.Header{}
	for k, v := range resp.Headers {
		hdr.Set(k, v)
	}
	return &http.Response{
		StatusCode: code,
		Status:     fmt.Sprintf("%d %s", code, http.StatusText(code)),
		Proto:      `HTTP/1.1`,
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     hdr,
		Body:       io.NopCloser(bytes.NewReader(resp.Body)),
		// 长度已知：框架（ReverseProxy）据此决定是否读取 Body，避免挂死
		ContentLength: int64(len(resp.Body)),
		Request:       req,
	}
}

// ErrTunnelUnavailable 无活跃隧道（调用方回退直连或报节点不可达）。
var ErrTunnelUnavailable = errors.New(`节点隧道不可用`)
