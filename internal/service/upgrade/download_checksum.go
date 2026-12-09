// download_checksum.go 发布方 SHA256SUMS 的获取与比对。
//
// 必须把「发布方压根没提供」与「提供了但取不到 / 解析不了」分开：
// 前者是正常的旧发布形态，后者是**校验能力被静默降级**——
// 两者若都返回「跳过」，一重校验会在无人察觉的情况下消失。
package upgrade

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
)

// checksumState SHA256SUMS 的获取状态。
//
// 必须把「发布方压根没提供」与「提供了但取不到 / 解析不了」分开：
// 前者是正常的旧发布形态，后者是**校验能力被静默降级**——
// 两者若都返回「跳过」，一重校验会在无人察觉的情况下消失。
type checksumState int

const (
	checksumAbsent  checksumState = iota // 发布方未提供（HTTP 404/403）
	checksumFetched                      // 拿到汇总文件正文
	checksumBroken                       // 提供了但下载失败 / 读不出内容
)

// verifyAgainstChecksum 取发布方的 SHA256SUMS 汇总文件并比对附件摘要。
//
// 校验对象是**附件本体**（压缩包），与构建脚本对归档计算摘要的口径一致。
// 返回的第二个值表示本次是否真正**比对过**：false 意味着这一重校验没有生效，
// 调用方据此决定「明确告知用户」还是「就此放行」。
//   - 发布方未提供汇总文件 → 未比对，返回 nil（不算失败）；
//   - 提供了但取不到 / 内容为空 → 未比对，返回错误（校验被降级，不能装作通过）；
//   - 汇总文件里没有本附件的条目 → 未比对，返回错误（发布产物不完整）；
//   - 有对应条目 → 实际比对，匹配返回 true，不匹配返回错误。
func verifyAgainstChecksum(client *http.Client, url, assetName, actual string) (bool, error) {
	state, body := fetchChecksumFile(client, url)
	switch state {
	case checksumAbsent:
		return false, nil
	case checksumBroken:
		return false, fmt.Errorf(`发布方提供了 %s 但未能取到，无法完成校验；请稍后重试或改用其它升级方式`, checksumFileName)
	}
	expected := checksumOf(string(body), assetName)
	if strings.Compare(expected, ``) == 0 {
		return false, fmt.Errorf(`%s 中没有 %s 的校验和，发布产物不完整，已拒绝该升级包`, checksumFileName, assetName)
	}
	if !strings.EqualFold(expected, actual) {
		return false, fmt.Errorf(`升级包与发布方校验和不匹配（期望 %s…，实际 %s…）`, expected[:12], actual[:12])
	}
	return true, nil
}

// verifyChecksumText 用调用方**直接提供**的汇总文件正文（上传升级包时粘贴 /
// 与压缩包一并上传的 SHA256SUMS）比对附件摘要，语义与 verifyAgainstChecksum 一致，
// 区别只在于校验和文本来自本地而非网络。
func verifyChecksumText(text, assetName, actual string) error {
	expected := checksumOf(text, assetName)
	if strings.Compare(expected, ``) == 0 {
		return fmt.Errorf(`提供的校验和中没有 %s 的条目`, assetName)
	}
	if !strings.EqualFold(expected, actual) {
		return fmt.Errorf(`升级包与提供的校验和不匹配（期望 %s…，实际 %s…）`, expected[:12], actual[:12])
	}
	return nil
}

// fetchChecksumFile 取附件同级的 SHA256SUMS（构建脚本产出的汇总校验和文件）。
// 空文件按「取不到」处理：发布侧产出异常时不能让校验悄悄失效。
func fetchChecksumFile(client *http.Client, assetURL string) (checksumState, []byte) {
	resp, err := client.Get(checksumURL(assetURL))
	if err != nil || resp == nil {
		return checksumBroken, nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden {
		return checksumAbsent, nil
	}
	if resp.StatusCode != http.StatusOK {
		return checksumBroken, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || len(bytes.TrimSpace(body)) == 0 {
		return checksumBroken, nil
	}
	return checksumFetched, body
}

// checksumURL 由附件地址推导 SHA256SUMS 地址（同一下载目录下的固定文件名）
func checksumURL(assetURL string) string {
	index := strings.LastIndex(assetURL, `/`)
	if index < 0 {
		return assetURL
	}
	return assetURL[:index+1] + checksumFileName
}

// checksumOf 从 SHA256SUMS 文本中取出 name 对应的 64 位十六进制摘要。
// 行为 `HEX  文件名`（sha256sum 默认两空格），文件名一律取路径尾段比较。
func checksumOf(text, name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		if _, err := hex.DecodeString(fields[0]); err != nil || len(fields[0]) != 64 {
			continue
		}
		// sha256sum 的二进制模式会写 "*文件名"，去掉该标记再比
		file := filepath.Base(strings.TrimPrefix(fields[len(fields)-1], `*`))
		if strings.Compare(file, name) == 0 {
			return fields[0]
		}
	}
	return ``
}
