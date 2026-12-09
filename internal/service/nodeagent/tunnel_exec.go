// tunnel_exec.go 子节点侧「隧道请求的落地执行」：主节点下发的 REST 请求在
// 本进程内交给 /api/agent/* 路由链执行，ws_open 则回环拨号本机 agent WS。
//
// 从 tunnel.go 拆出的原因：那边只管「拨号 + 退避 + 生命周期」，这边只管
// 「收到帧之后怎么在本机执行」，两条关注点的失败语义完全不同（一个是网络
// 抖动要重连，一个是入参/路由问题要如实回错误码）。
package nodeagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// tunnelRequest 处理一条主节点下发的 REST 请求：在本进程内交给 /api/agent/*
// 路由链执行（沿用本机 Key 走 NodeTokenAuth，路由与鉴权都不绕行）。
func (s *Service) tunnelRequest(ctx context.Context, req *nd.Req) *nd.Resp {
	if req == nil {
		return errorEnvelope(``, http.StatusBadRequest, `入参不合法`)
	}
	fail := func(code int, msg string) *nd.Resp {
		return errorEnvelope(req.Id, code, msg)
	}
	s.tunnelMu.Lock()
	engine := s.engine
	port := s.port
	s.tunnelMu.Unlock()
	apiKey, _, keyErr := s.currentAPIKey()
	if engine == nil {
		return fail(http.StatusServiceUnavailable, `本机路由未就绪`)
	}
	// 以回环地址作为来源执行：与「本机回环访问自己」等价，HostAllowlist 对
	// 回环恒放行；若管理员开启 IP 白名单，需要把 127.0.0.1 纳入白名单
	// （旧链路下主节点直连时白名单需要主节点 IP，两者语义一致）。
	base := `http://127.0.0.1:` + itoa(port)
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, base+req.Path, bytes.NewReader(req.Body))
	if err != nil {
		return fail(http.StatusBadRequest, `入参不合法`)
	}
	httpReq.Host = `127.0.0.1:` + itoa(port)
	httpReq.RemoteAddr = `127.0.0.1:0`
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}
	if strings.Compare(req.Query, ``) != 0 {
		httpReq.URL.RawQuery = req.Query
	}
	// 本机链路仍由 NodeTokenAuth 把关：注入本机 Key（URL host 只作地址形态，
	// 实际路由由引擎按完整路径匹配）
	if keyErr == nil && strings.Compare(apiKey, ``) != 0 {
		httpReq.Header.Set(nodeagentdata.HeaderAPIKey, apiKey)
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httpReq
	engine.HandleContext(c)
	return &nd.Resp{
		Id:      req.Id,
		Code:    rec.Code,
		Headers: flatRespHeaders(rec.Header()),
		Body:    rec.Body.Bytes(),
	}
}

// tunnelWSOpen 处理主节点的 WS 桥开启请求：用本机 Key 拨号本机 agent WS，
// 成功后挂载到隧道桥。
func (s *Service) tunnelWSOpen(ctx context.Context, open *nd.WSOpen, sid string) error {
	if open == nil {
		return errors.New(`桥开启参数缺失`)
	}
	s.tunnelMu.Lock()
	port := s.port
	conn := s.tunnelConn
	s.tunnelMu.Unlock()
	if port <= 0 {
		logger.Warn(`节点隧道 WS 桥被拒：本机监听端口不可用`,
			zap.String(`sid`, sid), zap.String(`path`, open.Path))
		return errors.New(`本机监听端口不可用`)
	}
	apiKey, _, err := s.currentAPIKey()
	if err != nil || strings.Compare(apiKey, ``) == 0 {
		logger.Warn(`节点隧道 WS 桥被拒：本机接入凭据不可用`, zap.Error(err))
		return errors.New(`本机接入凭据不可用`)
	}
	target := fmt.Sprintf(`ws://127.0.0.1:%d%s`, port, open.Path)
	if strings.Compare(open.Query, ``) != 0 {
		target += `?` + open.Query
	}
	header := http.Header{}
	for k, v := range open.Headers {
		// Upgrade / Connection / Sec-WebSocket-* 是浏览器与本机之间的握手头，
		// 回环拨号时由 dialer 自行生成（照抄会报 duplicate header）
		lk := strings.ToLower(k)
		if strings.Compare(lk, `upgrade`) == 0 || strings.Compare(lk, `connection`) == 0 || strings.HasPrefix(lk, `sec-websocket-`) {
			continue
		}
		header.Set(k, v)
	}
	header.Set(nodeagentdata.HeaderAPIKey, apiKey)
	dialer := websocket.Dialer{HandshakeTimeout: tunnelHandshakeTimeout}
	local, _, err := dialer.DialContext(ctx, target, header)
	if err != nil {
		logger.Warn(`节点隧道 WS 桥回环拨号失败`,
			zap.String(`sid`, sid), zap.String(`path`, open.Path), zap.Error(err))
		return err
	}
	if conn == nil {
		_ = local.Close()
		logger.Warn(`节点隧道 WS 桥被拒：隧道已断开`, zap.String(`sid`, sid))
		return errors.New(`隧道已断开`)
	}
	conn.BridgeFromChild(sid, local)
	return nil
}

// errorEnvelope 构造隧道错误信封（与面板响应信封同形，主节点按 code 判定）。
// id 可为空：入参本身不合法时没有可回填的请求 ID。
func errorEnvelope(id string, code int, msg string) *nd.Resp {
	body := `{"code":` + itoa(code) + `,"message":` + quoteJSON(msg) + `}`
	return &nd.Resp{
		Id:      id,
		Code:    code,
		Headers: map[string]string{`Content-Type`: `application/json`},
		Body:    []byte(body),
	}
}

// flatRespHeaders 把 http.Header 拍平成单值 map（多值头合并，隧道帧保持体积小）。
func flatRespHeaders(h http.Header) map[string]string {
	out := map[string]string{}
	for k, vals := range h {
		if len(vals) == 0 {
			continue
		}
		out[k] = strings.Join(vals, `, `)
	}
	return out
}

// itoa / quoteJSON 兜底工具（进程内执行失败时构造错误信封响应体）。
func itoa(code int) string {
	return fmt.Sprintf(`%d`, code)
}

func quoteJSON(msg string) string {
	encoded, err := json.Marshal(msg)
	if err != nil {
		return `""`
	}
	return string(encoded)
}
