// 通用小工具：dial 列表拼接。
package util

import "strings"

// JoinDials 用空格连接 dial 列表（render 与详情展示共用）。
func JoinDials(dials []string) string {
	result := ``
	for _, dial := range dials {
		if strings.Compare(dial, ``) == 0 {
			continue
		}
		if strings.Compare(result, ``) != 0 {
			result += ` `
		}
		result += dial
	}
	return result
}
