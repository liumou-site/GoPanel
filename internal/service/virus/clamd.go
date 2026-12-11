// clamd.go ClamAV 守护进程（clamd）协议客户端。
//
// 为什么自己实现协议而不引第三方库：面板只需要 INSTREAM / PING / VERSION /
// RELOAD 四条命令，协议是「z 前缀 + 0 结尾 + 4 字节大端长度分块」，实现量
// 不到两百行；引入库反而多一层依赖与版本风险（ClamAV 的 Go 客户端库多数
// 长期不更新）。同时保持「只走进程/socket，不链接 libclamav」，规避 GPL 传染。
package virus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

// 协议常量
const (
	// clamdCmdPrefix 命令前缀（z 表示 zero-terminated）
	clamdCmdPrefix = `z`
	// clamdChunkSize INSTREAM 单块字节数
	clamdChunkSize = 64 << 10
	// clamdMaxResponse 单条响应上限（签名串很短，留足余量防异常服务端）
	clamdMaxResponse = 8 << 10
)

// ErrEngineUnavailable 引擎不可达（连接失败 / 超时 / 应答异常）。
var ErrEngineUnavailable = errors.New(`ClamAV 引擎不可达`)

// ScanResult 单次扫描结果。
type ScanResult struct {
	// Infected 是否命中
	Infected bool
	// Signature 命中的签名串（未命中为空）
	Signature string
	// Raw clamd 原始应答（排查用）
	Raw string
}

// Client clamd 协议客户端（每次命令一条短连接，避免长连接在引擎重启后失效）。
type Client struct {
	network string        // tcp / unix
	address string        // host:port 或 socket 路径
	timeout time.Duration // 单次命令超时
}

// NewClient 按地址创建客户端。支持三种写法：
//
//	tcp://127.0.0.1:3310
//	unix:///run/clamav/clamd.ctl
//	127.0.0.1:3310（缺省按 TCP 解释）
func NewClient(address string, timeout time.Duration) (*Client, error) {
	addr := strings.TrimSpace(address)
	if addr == `` {
		return nil, fmt.Errorf(`引擎地址为空`)
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	switch {
	case strings.HasPrefix(addr, `unix://`):
		path := strings.TrimPrefix(addr, `unix://`)
		if strings.Compare(path, ``) == 0 {
			return nil, fmt.Errorf(`unix socket 路径为空`)
		}
		return &Client{network: `unix`, address: path, timeout: timeout}, nil
	case strings.HasPrefix(addr, `tcp://`):
		host := strings.TrimPrefix(addr, `tcp://`)
		if strings.Compare(host, ``) == 0 {
			return nil, fmt.Errorf(`tcp 地址为空`)
		}
		return &Client{network: `tcp`, address: host, timeout: timeout}, nil
	default:
		return &Client{network: `tcp`, address: addr, timeout: timeout}, nil
	}
}

// Address 返回客户端使用的地址（状态展示用）。
func (c *Client) Address() string {
	if strings.Compare(c.network, `unix`) == 0 {
		return `unix://` + c.address
	}
	return `tcp://` + c.address
}

// dial 建立连接并设置截止时间。
func (c *Client) dial(ctx context.Context, timeout time.Duration) (net.Conn, error) {
	d := net.Dialer{Timeout: c.timeout}
	conn, err := d.DialContext(ctx, c.network, c.address)
	if err != nil {
		return nil, fmt.Errorf(`%w: %v`, ErrEngineUnavailable, err)
	}
	if timeout <= 0 {
		timeout = c.timeout
	}
	if err = conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// command 发送一条简单命令并读取应答。
func (c *Client) command(ctx context.Context, cmd string) (string, error) {
	conn, err := c.dial(ctx, c.timeout)
	if err != nil {
		return ``, err
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.Write([]byte(clamdCmdPrefix + cmd + "\x00")); err != nil {
		return ``, fmt.Errorf(`%w: 写入命令失败: %v`, ErrEngineUnavailable, err)
	}
	return readResponse(conn)
}

// Ping 探活（应答 PONG）。
func (c *Client) Ping(ctx context.Context) error {
	raw, err := c.command(ctx, `PING`)
	if err != nil {
		return err
	}
	if strings.Compare(strings.TrimSpace(raw), `PONG`) != 0 {
		return fmt.Errorf(`%w: 非预期应答 %q`, ErrEngineUnavailable, raw)
	}
	return nil
}

// Version 读取引擎版本与病毒库信息。
func (c *Client) Version(ctx context.Context) (string, error) {
	raw, err := c.command(ctx, `VERSION`)
	if err != nil {
		return ``, err
	}
	return strings.TrimSpace(raw), nil
}

// Reload 重新加载病毒库（不上传新库，仅让 clamd 读取磁盘上的新文件）。
func (c *Client) Reload(ctx context.Context) error {
	raw, err := c.command(ctx, `RELOAD`)
	if err != nil {
		return err
	}
	if strings.Contains(strings.ToUpper(raw), `ERROR`) {
		return fmt.Errorf(`重载病毒库失败: %s`, strings.TrimSpace(raw))
	}
	return nil
}

// ScanFile 扫描磁盘文件（INSTREAM：内容经 socket 推给 clamd）。
//
// 之所以默认走 INSTREAM 而不是 SCAN <path>：SCAN 要求 clamd 进程能看到同一
// 路径 —— 容器形态下必须把每个扫描目录按原路径挂进容器，漏挂一个就报
// "No such file"；INSTREAM 只依赖网络，容器 / 宿主机 / 远端引擎行为一致。
// 代价是多一次读盘，且受 clamd 的 StreamMaxLength 限制（面板按体积上限跳过）。
func (c *Client) ScanFile(ctx context.Context, path string, size int64) (ScanResult, error) {
	f, err := os.Open(path) // #nosec G304 -- 路径由扫描服务校验（绝对路径 + 排除伪文件系统）
	if err != nil {
		return ScanResult{}, err
	}
	defer func() { _ = f.Close() }()
	timeout := c.scanTimeout(size)
	return c.scanReader(ctx, f, timeout)
}

// scanTimeout 按文件体积放宽超时：基础 60 秒 + 每 20MB 加 30 秒，最长 30 分钟。
func (c *Client) scanTimeout(size int64) time.Duration {
	base := c.timeout
	if size <= 0 {
		return base
	}
	extra := time.Duration(size/(20<<20)) * 30 * time.Second
	total := base + extra
	if total > 30*time.Minute {
		total = 30 * time.Minute
	}
	return total
}

// scanReader 以 INSTREAM 推送内容并解析结果。
func (c *Client) scanReader(ctx context.Context, r io.Reader, timeout time.Duration) (ScanResult, error) {
	conn, err := c.dial(ctx, timeout)
	if err != nil {
		return ScanResult{}, err
	}
	defer func() { _ = conn.Close() }()

	if _, err = conn.Write([]byte(clamdCmdPrefix + `INSTREAM` + "\x00")); err != nil {
		return ScanResult{}, fmt.Errorf(`%w: 写入命令失败: %v`, ErrEngineUnavailable, err)
	}
	if err = streamChunks(conn, r); err != nil {
		return ScanResult{}, err
	}
	raw, err := readResponse(conn)
	if err != nil {
		return ScanResult{}, err
	}
	return parseScanResponse(raw)
}
