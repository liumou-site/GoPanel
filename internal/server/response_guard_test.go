// response_guard_test.go 响应规范防回归门禁。
//
// 把「统一标准返回」固化为可执行约束：
//  1. handler 层禁止 gin.H——响应数据必须走 model 包的强类型后缀模型；
//  2. handler 层禁止直接 c.JSON——成功 / 错误统一走标准响应库
//     cnb.cool/liuyi178/library/response 的信封函数（Success /
//     SuccessWithMessage / NewListResponse / ErrorResponse /
//     BadRequest / ...），保证 code / message / timestamp /
//     request_id 全链路一致。
//
// 允许清单：附件 / 文件流下载不属于 API 信封范围（Content-Disposition
// 已声明），按文件名放行。
package server

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rawJSONAllowed 附件下载类接口允许直接写 JSON 响应（非 API 信封语义）。
var rawJSONAllowed = map[string]bool{
	// settings/transfer.go 导出配置包为 .json 附件下载
	"transfer.go": true,
}

func TestHandlerResponsesStayTyped(t *testing.T) {
	root := filepath.Join(`..`, `handler`)
	ginHRe := regexp.MustCompile(`gin\.H{`)
	rawJSONRe := regexp.MustCompile(`[^.\w]c\.JSON\(`)

	var offenders []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, `.go`) || strings.HasSuffix(path, `_test.go`) {
			return nil
		}
		content, readErr := os.ReadFile(path) // #nosec G304 -- 测试内固定目录遍历
		if readErr != nil {
			return readErr
		}
		base := filepath.Base(path)
		text := string(content)
		for _, m := range ginHRe.FindAllStringIndex(text, -1) {
			line := 1 + strings.Count(text[:m[0]], "\n")
			offenders = append(offenders, path+`:`+itoa(line)+` 使用 gin.H（应改用 model 包强类型响应模型）`)
		}
		if !rawJSONAllowed[base] {
			for _, m := range rawJSONRe.FindAllStringIndex(text, -1) {
				line := 1 + strings.Count(text[:m[0]], "\n")
				offenders = append(offenders, path+`:`+itoa(line)+` 直接 c.JSON（应走标准响应库统一信封）`)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf(`遍历 handler 目录失败: %v`, err)
	}
	if len(offenders) > 0 {
		t.Fatalf(`发现 %d 处响应规范违规：\n%s`, len(offenders), strings.Join(offenders, "\n"))
	}
}

// itoa 避免 test 文件引入 strconv 只为一个 int 转字符串。
func itoa(n int) string {
	if n == 0 {
		return `0`
	}
	digits := ``
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
