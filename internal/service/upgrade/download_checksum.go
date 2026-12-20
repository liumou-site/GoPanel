// download_checksum.go 发布方 SHA256SUMS 的获取与比对。
//
// 任一形态的缺失（未提供 / 取不到 / 解析不了 / 缺条目）都按失败处理：
// 升级包完整性校验不允许静默降级，发布产物不完整时宁可拒绝安装。
package upgrade

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// upgradeSigningPublicKeyEnv 可选 Ed25519 发布签名公钥（hex 或 base64 32 字节）。
// 配置后强制校验附件同级 SHA256SUMS.sig（对 SHA256SUMS 原文的 Ed25519 签名），
// 缺失/无效/公钥非法均 fail-closed，避免仅靠传输层信任更新包。
const upgradeSigningPublicKeyEnv = `GOPANEL_UPGRADE_PUBKEY`

// checksumState SHA256SUMS 的获取状态。
type checksumState int

const (
	checksumAbsent  checksumState = iota // 发布方未提供（HTTP 404/403）
	checksumFetched                      // 拿到汇总文件正文
	checksumBroken                       // 提供了但下载失败 / 读不出内容
)

// verifyAgainstChecksum 取发布方的 SHA256SUMS 汇总文件并比对附件摘要。
//
// 校验对象是**附件本体**（压缩包），与构建脚本对归档计算摘要的口径一致。
// 返回的第二个值表示本次是否真正**比对过**：当前实现下只有真正比对通过才返回
// true，任何取不到 / 缺失 / 不匹配的情况都视为失败（fail-closed，SEC-02）：
//   - 发布方未提供汇总文件（404/403）→ 返回错误（不能把「没有校验和」当作通过）；
//   - 提供了但取不到 / 内容为空 → 返回错误（校验被降级，不能装作通过）；
//   - 汇总文件里没有本附件的条目 → 返回错误（发布产物不完整）；
//   - 有对应条目 → 实际比对，匹配返回 true，不匹配返回错误。
func verifyAgainstChecksum(client *http.Client, url, assetName, actual string) (bool, error) {
	state, body := fetchChecksumFile(client, url)
	switch state {
	case checksumAbsent:
		return false, fmt.Errorf(`发布方未提供 %s，无法校验升级包完整性，已拒绝该升级包；请稍后重试或改用其它升级方式`, checksumFileName)
	case checksumBroken:
		return false, fmt.Errorf(`发布方提供了 %s 但未能取到，无法完成校验；请稍后重试或改用其它升级方式`, checksumFileName)
	}
	if err := verifyChecksumSignature(client, url, body); err != nil {
		return false, err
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

// verifyChecksumSignature 在配置发布签名公钥时校验 SHA256SUMS 的 Ed25519 签名。
func verifyChecksumSignature(client *http.Client, assetURL string, sums []byte) error {
	rawKey := strings.TrimSpace(os.Getenv(upgradeSigningPublicKeyEnv))
	if rawKey == `` {
		return nil
	}
	keyBytes, err := decodePublicKey(rawKey)
	if err != nil {
		return fmt.Errorf(`升级签名公钥配置无效：%w`, err)
	}
	sigResp, err := client.Get(checksumURL(assetURL) + `.sig`)
	if err != nil || sigResp == nil {
		return fmt.Errorf(`获取升级签名失败，已拒绝该升级包`)
	}
	defer func() { _ = sigResp.Body.Close() }()
	if sigResp.StatusCode != http.StatusOK {
		return fmt.Errorf(`发布方未提供 %s.sig 签名文件，已拒绝该升级包`, checksumFileName)
	}
	sigText, err := io.ReadAll(io.LimitReader(sigResp.Body, 4<<10))
	if err != nil {
		return fmt.Errorf(`读取升级签名失败，已拒绝该升级包`)
	}
	sig, err := decodeSignature(string(sigText))
	if err != nil {
		return fmt.Errorf(`升级签名格式无效：%w`, err)
	}
	if !ed25519.Verify(ed25519.PublicKey(keyBytes), sums, sig) {
		return fmt.Errorf(`升级包校验和签名验证失败，已拒绝该升级包`)
	}
	return nil
}

// decodePublicKey 解析 hex 或 base64 编码的 32 字节 Ed25519 公钥。
func decodePublicKey(raw string) ([]byte, error) {
	if data, err := hex.DecodeString(raw); err == nil && len(data) == ed25519.PublicKeySize {
		return data, nil
	}
	if data, err := base64.StdEncoding.DecodeString(raw); err == nil && len(data) == ed25519.PublicKeySize {
		return data, nil
	}
	return nil, fmt.Errorf(`需要 32 字节 Ed25519 公钥（hex 或 base64）`)
}

// decodeSignature 解析 64 字节签名（hex 或 base64，忽略首尾空白）。
func decodeSignature(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if data, err := hex.DecodeString(raw); err == nil && len(data) == ed25519.SignatureSize {
		return data, nil
	}
	if data, err := base64.StdEncoding.DecodeString(raw); err == nil && len(data) == ed25519.SignatureSize {
		return data, nil
	}
	return nil, fmt.Errorf(`需要 64 字节 Ed25519 签名（hex 或 base64）`)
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
