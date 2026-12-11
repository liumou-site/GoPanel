// clamd_proto.go clamd 协议编解码：INSTREAM 分块、应答读取与解析。
package virus

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// streamChunks 按协议分块推送内容，并以 4 字节零结尾。
func streamChunks(w io.Writer, r io.Reader) error {
	buf := make([]byte, clamdChunkSize)
	var size [4]byte
	for {
		n, err := r.Read(buf)
		if n > 0 {
			binary.BigEndian.PutUint32(size[:], uint32(n)) // #nosec G115 -- n <= len(buf) = 64KB
			if _, werr := w.Write(size[:]); werr != nil {
				return fmt.Errorf(`%w: 推送数据失败: %v`, ErrEngineUnavailable, werr)
			}
			if _, werr := w.Write(buf[:n]); werr != nil {
				return fmt.Errorf(`%w: 推送数据失败: %v`, ErrEngineUnavailable, werr)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf(`读取待扫描内容失败: %v`, err)
		}
	}
	if _, err := w.Write([]byte{0, 0, 0, 0}); err != nil {
		return fmt.Errorf(`%w: 结束推送失败: %v`, ErrEngineUnavailable, err)
	}
	return nil
}

// readResponse 读取一条以 \0 结尾的应答。
func readResponse(r io.Reader) (string, error) {
	br := bufio.NewReaderSize(io.LimitReader(r, clamdMaxResponse), clamdMaxResponse)
	var sb strings.Builder
	for {
		b, err := br.ReadByte()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ``, fmt.Errorf(`%w: 读取应答失败: %v`, ErrEngineUnavailable, err)
		}
		if b == 0 {
			break
		}
		sb.WriteByte(b)
	}
	out := strings.TrimRight(sb.String(), "\r\n")
	if strings.Compare(out, ``) == 0 {
		return ``, fmt.Errorf(`%w: 空应答`, ErrEngineUnavailable)
	}
	return out, nil
}

// parseScanResponse 解析扫描应答。
//
// 形态：
//
//	stream: OK
//	stream: Win.Test.EICAR_HDB-1 FOUND
//	INSTREAM size limit exceeded. ERROR
func parseScanResponse(raw string) (ScanResult, error) {
	res := ScanResult{Raw: raw}
	text := strings.TrimSpace(raw)
	upper := strings.ToUpper(text)
	if strings.HasSuffix(upper, ` FOUND`) {
		res.Infected = true
		body := strings.TrimSuffix(text, ` FOUND`)
		if idx := strings.LastIndex(body, `: `); idx >= 0 {
			body = body[idx+2:]
		}
		res.Signature = strings.TrimSpace(body)
		if strings.Compare(res.Signature, ``) == 0 {
			res.Signature = `unknown`
		}
		return res, nil
	}
	if strings.HasSuffix(upper, `ERROR`) || strings.Contains(upper, `ERROR`) {
		return res, fmt.Errorf(`引擎返回错误: %s`, text)
	}
	if strings.HasSuffix(upper, `OK`) {
		return res, nil
	}
	return res, fmt.Errorf(`无法识别的引擎应答: %s`, text)
}

// parseSignatureInfo 从 VERSION 应答解析版本 / 病毒库序号 / 病毒库日期。
//
// 应答形态：ClamAV 1.4.3/27654/Wed Dec 10 07:22:31 2025
func parseSignatureInfo(version string) (engine, sigVersion, sigDate string, ageDays int) {
	ageDays = -1
	text := strings.TrimSpace(version)
	if strings.Compare(text, ``) == 0 {
		return
	}
	body := strings.TrimPrefix(text, `ClamAV `)
	parts := strings.SplitN(body, `/`, 3)
	engine = strings.TrimSpace(parts[0])
	if len(parts) > 1 {
		sigVersion = strings.TrimSpace(parts[1])
		if _, err := strconv.ParseInt(sigVersion, 10, 64); err != nil {
			sigVersion = ``
		}
	}
	if len(parts) > 2 {
		sigDate = strings.TrimSpace(parts[2])
		if t, err := time.Parse(`Mon Jan 2 15:04:05 2006`, sigDate); err == nil {
			days := int(time.Since(t).Hours() / 24)
			if days < 0 {
				days = 0
			}
			ageDays = days
		}
	}
	return
}
