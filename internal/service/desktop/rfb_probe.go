// rfb_probe.go 链路失败后的「面板侧 RFB 预检」：把 guacd 的笼统错误翻译成可执行结论。
//
// 为什么必须有它（这条是踩出来的）：guacd 对「口令不对」和「连不上采集端」
// 返回**完全相同**的 error,"Aborted. See logs.",519 —— 真实原因只写进 guacd 日志。
// 于是「配置了 VNC 口令还是不行」和「guacd 在 docker 容器里连不到采集端」
// 在面板上长成同一个 519，使用者无从下手。
//
// 面板自己会 RFB：直连采集端走一遍版本协商 + 认证（None / VNC Authentication），
// 与 guacd 用同一份口令，于是三种失败可以分开：
//   - 认证被拒 → 口令与采集端不一致（改 vnc_password，或重置面板自管实例的口令）；
//   - 面板直连正常 → 采集端和口令都没问题，坏在 guacd → 采集端之间（docker netns）；
//   - 直连都失败 → 采集端本身不可达。
//
// 只做诊断，不做代理：连上即断开，不请求画面。
package desktop

import (
	"crypto/des" // #nosec G502 -- RFB VNC Authentication 协议固定要求 DES，非自主选择弱加密
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"net"
	"strings"
	"time"
)

// rfbProbeTimeout RFB 预检的总预算（本机直连通常数十毫秒）。
const rfbProbeTimeout = 3 * time.Second

// vncDiagKind 预检结论的类别。
type vncDiagKind int

const (
	vncDiagOK            vncDiagKind = iota // TCP + 版本协商 + 认证全部通过
	vncDiagUnreachable                      // TCP 建连失败
	vncDiagAuthFailed                       // 认证被拒（口令不匹配）
	vncDiagAuthUnknown                      // 服务端要求预检不支持的认证方式（如 VeNCrypt/TLS），口令无法验证
	vncDiagProtocolError                    // RFB 协议交互异常
)

// vncDiagnosis 一次 RFB 预检的结论。
type vncDiagnosis struct {
	kind vncDiagKind
	text string // 一句话结论（中文，直接拼进失败原因）
}

// diagnoseVNC 直连采集端做一次 RFB 握手 + 认证，给出结论。
func diagnoseVNC(addr, password string) vncDiagnosis {
	conn, err := net.DialTimeout(`tcp`, addr, rfbProbeTimeout)
	if err != nil {
		return vncDiagnosis{kind: vncDiagUnreachable,
			text: fmt.Sprintf(`面板直连采集端 %s 也失败（%v）`, addr, err)}
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(rfbProbeTimeout))
	kind, detail := rfbHandshake(conn, password)
	switch kind {
	case vncDiagOK:
		return vncDiagnosis{kind: vncDiagOK,
			text: fmt.Sprintf(`面板直连采集端 %s 并通过认证：采集端与口令都没问题，`+
				`坏在 guacd 到采集端之间（guacd 若跑在 docker 容器里，容器内的 127.0.0.1 指向容器自身）`, addr)}
	case vncDiagAuthFailed:
		return vncDiagnosis{kind: vncDiagAuthFailed,
			text: fmt.Sprintf(`面板直连采集端 %s 认证被拒：vnc_password 与采集端的实际口令不一致`, addr)}
	case vncDiagAuthUnknown:
		return vncDiagnosis{kind: vncDiagAuthUnknown,
			text: fmt.Sprintf(`采集端 %s 要求预检不支持的认证方式（%s），口令无法自动验证；`+
				`请自行核对口令，并查看 guacd 日志中的真实原因`, addr, detail)}
	default:
		return vncDiagnosis{kind: vncDiagProtocolError,
			text: fmt.Sprintf(`面板直连采集端 %s 协议交互异常（%s）`, addr, detail)}
	}
}

// rfbHandshake 在已建连的 TCP 上完成版本协商与认证，返回结论类别。
func rfbHandshake(conn net.Conn, password string) (vncDiagKind, string) {
	// 版本协商：服务端先发 "RFB xxx.yyy\n"（12 字节），客户端回一个双方都支持的版本。
	var version [12]byte
	if _, err := io.ReadFull(conn, version[:]); err != nil {
		return vncDiagProtocolError, `未读到 RFB 版本: ` + err.Error()
	}
	major, minor, ok := parseRFBVersion(string(version[:]))
	if !ok {
		return vncDiagProtocolError, `RFB 版本号无法解析（` + strings.TrimSpace(string(version[:])) + `）`
	}
	reply := []byte("RFB 003.008\n")
	if major != 3 {
		return vncDiagProtocolError, fmt.Sprintf(`不支持的 RFB 主版本 %d`, major)
	}
	if minor < 8 {
		reply = []byte(fmt.Sprintf("RFB 003.%03d\n", minRFBMinor(minor)))
	}
	if _, err := conn.Write(reply); err != nil {
		return vncDiagProtocolError, `版本应答失败: ` + err.Error()
	}
	return rfbAuthenticate(conn, minor, password)
}

// rfbAuthenticate 按版本选择认证方式并验证口令。
func rfbAuthenticate(conn net.Conn, minor int, password string) (vncDiagKind, string) {
	var types []byte
	if minor >= 7 {
		var count [1]byte
		if _, err := io.ReadFull(conn, count[:]); err != nil {
			return vncDiagProtocolError, `未读到认证方式列表: ` + err.Error()
		}
		types = make([]byte, count[0])
		if _, err := io.ReadFull(conn, types); err != nil {
			return vncDiagProtocolError, `认证方式列表读取失败: ` + err.Error()
		}
		if len(types) == 0 {
			// 拒绝连接：其后跟着失败原因字符串，读出来放进结论
			return vncDiagProtocolError, `服务端拒绝连接（` + readRFBReason(conn) + `）`
		}
	} else {
		// RFB 3.3：认证方式是 4 字节整数（0 表示拒绝）
		var raw [4]byte
		if _, err := io.ReadFull(conn, raw[:]); err != nil {
			return vncDiagProtocolError, `未读到认证方式: ` + err.Error()
		}
		value := binary.BigEndian.Uint32(raw[:])
		if value == 0 {
			return vncDiagProtocolError, `服务端拒绝连接（` + readRFBReason(conn) + `）`
		}
		types = []byte{byte(value)} // #nosec G115 -- RFB 认证方式编号是单字节枚举，高位无意义
	}
	// 要验证口令就优先 VNC Authentication；口令为空时优先 None（采集端不要求认证的常态）
	const (
		typeNone = 1
		typeVNC  = 2
	)
	selected := byte(0)
	for _, t := range types {
		if t == typeVNC && strings.Compare(password, ``) != 0 {
			selected = t
			break
		}
		if t == typeNone && strings.Compare(password, ``) == 0 {
			selected = t
			break
		}
	}
	if selected == 0 {
		for _, t := range types {
			if t == typeNone || t == typeVNC {
				selected = t
				break
			}
		}
	}
	if selected == 0 {
		return vncDiagAuthUnknown, formatSecurityTypes(types)
	}
	// 3.7/3.8：客户端必须把选中的认证方式回写给服务端（3.3 由服务端直接指定，无需回写）
	if minor >= 7 {
		if _, err := conn.Write([]byte{selected}); err != nil {
			return vncDiagProtocolError, `认证方式应答失败: ` + err.Error()
		}
	}
	switch selected {
	case typeNone:
		if minor >= 8 {
			// 3.8 起 None 也回 SecurityResult（0=成功）
			if result, err := readRFBResult(conn); err != nil {
				return vncDiagProtocolError, `认证结果读取失败: ` + err.Error()
			} else if result != 0 {
				return vncDiagAuthFailed, ``
			}
		}
		return vncDiagOK, ``
	default:
		return rfbVNCAuth(conn, password)
	}
}

// minRFBMinor 次版本回退到客户端支持的档位（3.3 / 3.7 / 3.8 三档，更高按 3.7 处理）。
func minRFBMinor(minor int) int {
	if minor >= 7 {
		return 7
	}
	return 3
}

// rfbVNCAuth VNC Authentication（挑战-应答，DES，口令取前 8 字节）。
// 前置条件：认证方式已在调用方回写给服务端。
func rfbVNCAuth(conn net.Conn, password string) (vncDiagKind, string) {
	challenge := make([]byte, 16)
	if _, err := io.ReadFull(conn, challenge); err != nil {
		return vncDiagProtocolError, `未读到认证挑战: ` + err.Error()
	}
	response, err := vncAuthResponse(password, challenge)
	if err != nil {
		return vncDiagProtocolError, `计算认证应答失败: ` + err.Error()
	}
	if _, err := conn.Write(response); err != nil {
		return vncDiagProtocolError, `认证应答发送失败: ` + err.Error()
	}
	result, err := readRFBResult(conn)
	if err != nil {
		return vncDiagProtocolError, `认证结果读取失败: ` + err.Error()
	}
	if result != 0 {
		return vncDiagAuthFailed, ``
	}
	return vncDiagOK, ``
}

// vncAuthResponse 按 RFB 规则计算挑战应答：口令截断/补零到 8 字节、逐字节位反转作 DES 密钥，
// 对两个 8 字节挑战块做 DES-ECB 加密。
func vncAuthResponse(password string, challenge []byte) ([]byte, error) {
	if len(challenge) != 16 {
		return nil, fmt.Errorf(`挑战长度应为 16 字节（当前 %d）`, len(challenge))
	}
	key := make([]byte, 8)
	copy(key, password)
	for i := range key {
		key[i] = bits.Reverse8(key[i])
	}
	block, err := des.NewCipher(key) // #nosec G405 -- RFB 协议规定挑战应答用 DES-ECB，仅用于连通性诊断
	if err != nil {
		return nil, err
	}
	response := make([]byte, 16)
	block.Encrypt(response[0:8], challenge[0:8])
	block.Encrypt(response[8:16], challenge[8:16])
	return response, nil
}

// readRFBResult 读 4 字节认证结果（0=成功）。
func readRFBResult(conn net.Conn) (uint32, error) {
	var raw [4]byte
	if _, err := io.ReadFull(conn, raw[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(raw[:]), nil
}

// readRFBReason 读服务端拒绝原因（u32 长度 + UTF-8 文本）。
func readRFBReason(conn net.Conn) string {
	var raw [4]byte
	if _, err := io.ReadFull(conn, raw[:]); err != nil {
		return `原因未知`
	}
	length := binary.BigEndian.Uint32(raw[:])
	if length == 0 || length > 1024 {
		return `原因未知`
	}
	text := make([]byte, length)
	if _, err := io.ReadFull(conn, text); err != nil {
		return `原因未知`
	}
	return string(text)
}

// parseRFBVersion 解析 "RFB 003.008\n" 形式的版本号。
func parseRFBVersion(raw string) (major, minor int, ok bool) {
	var a, b int
	if _, err := fmt.Sscanf(raw, "RFB %03d.%03d", &a, &b); err != nil {
		return 0, 0, false
	}
	return a, b, true
}

// formatSecurityTypes 把认证方式编号列表转成可读文本。
func formatSecurityTypes(types []byte) string {
	names := map[byte]string{
		1: `None`, 2: `VNC Authentication`, 5: `RA2ne`, 6: `RA2`,
		16: `Tight`, 17: `Ultra`, 18: `TLS`, 19: `VeNCrypt`, 20: `VeNCrypt`,
		22: `SRP`, 23: `ARD`,
	}
	out := make([]string, 0, len(types))
	for _, t := range types {
		if name, known := names[t]; known {
			out = append(out, name)
		} else {
			out = append(out, fmt.Sprintf(`类型 %d`, t))
		}
	}
	return strings.Join(out, `、`)
}
