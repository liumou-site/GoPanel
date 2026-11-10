package aiasset

import (
	"errors"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

func isNotFound(err error) bool { return errors.Is(err, berrors.ErrNotFound) }

func nowSeconds() int64 { return time.Now().Unix() }

// modelsURL 按 OpenAI 兼容约定拼接 /models 地址。
// 平台 BaseURL 若已含 /v1 则得到 /v1/models，否则为 /models（DeepSeek 形态）。
func modelsURL(base string) string {
	return strings.TrimRight(strings.TrimSpace(base), `/`) + `/models`
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit] + `...`
}
