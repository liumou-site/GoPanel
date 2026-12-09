// daemon_config_mirror.go 镜像加速地址的归一化与冲突判定。
//
// 从 daemon_status_items_list.go 拆出（单文件 ≤ 300 行门禁）：镜像加速是本
// 面板唯一「按集合比对」的配置项，而它的比对口径又与写盘去重、重复项拦截
// 共用同一套规则 —— 分散在三处时，改比对忘了改写入就会让「保存前后不一致」。
//
// 两条规则贯穿始终：
//   - **结尾斜杠不算差异**：`https://x.com` 与 `https://x.com/` 是同一个源，
//     按原样比对会把「已生效」误报成「待重启」；
//   - **同一地址不重复**：重复的加速地址不会加速，只会让配置比实际复杂，
//     因此在写盘时拦截。
package container

import (
	"fmt"
	"net/url"
	"strings"
)

// normalizeMirrorURL 归一化单个镜像加速地址：裁剪空白、去掉结尾斜杠。
//
// 只做「不改变语义」的整形：scheme 与 host 按 URL 规范小写，path 原样保留
// （部分加速源以路径区分，不能擅自小写或折叠）。解析失败时退回纯文本裁剪，
// 让后续的合法性校验去报错，而不是在这里抛一个用户看不懂的解析错误。
func normalizeMirrorURL(raw string) string {
	text := strings.TrimSpace(raw)
	if strings.Compare(text, ``) == 0 {
		return ``
	}
	parsed, err := url.Parse(text)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return strings.TrimRight(text, `/`)
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	// 结尾斜杠是同一地址的另一种写法，统一去掉后再比较与落盘
	return strings.TrimRight(parsed.String(), `/`)
}

// normalizeMirrorList 归一化镜像加速列表：逐项整形、丢弃空项、按出现顺序去重。
//
// 去重保留首次出现的写法：用户输入的顺序即探测顺序，重排会改变语义；
// 而归一化后的地址才是「同一个源」的判定依据。
func normalizeMirrorList(list []string) []string {
	out := make([]string, 0, len(list))
	seen := make(map[string]struct{}, len(list))
	for _, raw := range list {
		item := normalizeMirrorURL(raw)
		if strings.Compare(item, ``) == 0 {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

// validateRegistryMirrors 校验镜像加速地址，并归一化（去尾斜杠 + 去重）。
//
// 拦截的是「写进去会让 Docker 不按预期工作」的两类问题：
//   - 缺 scheme（`docker.1ms.run`）或 scheme 非 http(s)：Docker 会当成非法
//     地址，拉镜像直接失败；
//   - 同一地址重复（含 `https://x` 与 `https://x/` 这种同址异写）：不加速，
//     只让配置更难读。
//
// 归一化成功后再返回，保证「写进 daemon.json 的」与「状态页比对的」是同一套写法。
func validateRegistryMirrors(list []string) ([]string, error) {
	// 重复判定用「去重前」的归一化序列：normalizeMirrorList 自己就会去重，
	// 拿它的结果再查重永远查不到。
	normalized := make([]string, 0, len(list))
	seen := make(map[string]string, len(list))
	for _, raw := range list {
		item := normalizeMirrorURL(raw)
		if strings.Compare(item, ``) == 0 {
			continue
		}
		if err := validateMirrorURL(item); err != nil {
			return nil, err
		}
		if prev, ok := seen[item]; ok {
			// 带业务错误码：handler 据此回 400，而不是当成 500 内部错误
			return nil, invalidError(`镜像加速地址重复: %s 与 %s 指向同一个源`, prev, raw)
		}
		seen[item] = raw
		normalized = append(normalized, item)
	}
	return normalized, nil
}

// validateMirrorURL 校验单个镜像加速地址的合法性。
func validateMirrorURL(item string) error {
	parsed, err := url.Parse(item)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return fmt.Errorf(`镜像加速地址不合法（需如 https://docker.1ms.run）: %s`, item)
	}
	if !strings.EqualFold(parsed.Scheme, `http`) && !strings.EqualFold(parsed.Scheme, `https`) {
		return fmt.Errorf(`镜像加速地址必须以 http:// 或 https:// 开头: %s`, item)
	}
	return nil
}

// sameMirrorSet 忽略顺序、忽略结尾斜杠地比较两组镜像加速地址。
//
// 与 sameStringSet 的区别只有一点，但这一点很关键：比对前先归一化，
// 于是 `https://mirror.example/` 与 `https://mirror.example` 视为同一项。
func sameMirrorSet(configured, runtime []string) bool {
	return sameStringSet(normalizeMirrorList(configured), normalizeMirrorList(runtime))
}

// mirrorListText 镜像加速列表的展示文本（归一化后拼接，界面口径与落盘一致）
func mirrorListText(list []string) string {
	return strings.Join(normalizeMirrorList(list), `, `)
}
