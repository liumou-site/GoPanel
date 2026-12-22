// envfile.go 编排项目 .env 的统一读写规范。
//
// 统一规范（手动添加服务 / 商店安装服务共用同一份实现）：
//  1. 位置：编排文件所在目录（compose 项目根目录）下的 .env，明文保存；
//  2. 格式：KEY=VALUE 一行一个，值一律明文（不做 base64 / 加密），
//     含空格、# 或引号的值自动加双引号并转义；
//  3. 合并：写入时保留 .env 中已有的条目（含 # 注释行与空行），
//     只覆盖同名的键、追加缺失的键，避免把用户手工填的仓库变量冲掉；
//  4. 示例：另存一份 .env.example（脱敏模板），仅首次生成，不覆盖用户改动。
package envfile

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// MaxBytes .env 文本最大字节数（128KB，与编排环境变量编辑接口一致）。
const MaxBytes = 128 << 10

// FileName 编排项目环境变量文件名（固定放在 compose 文件同目录，即项目根目录）。
const FileName = `.env`

// ExampleFileName 脱敏示例文件名（KEY= 模板，供手工部署参考）。
const ExampleFileName = `.env.example`

// ExampleHeader .env.example 首部说明。
const ExampleHeader = `# 由 GoPanel 生成的环境变量模板（不含真实值，请勿直接使用）`

// Entry 变量条目（Key 为空表示注释行 / 空行）。
type Entry struct {
	Key     string // 变量名（注释行/空行为空）
	Value   string // 变量值
	Comment bool   // 是否为注释行 / 空行
	Raw     string // 原始行文本（保留注释与排版）
}

// Parse 解析 .env 文本为条目列表（注释与空行原样保留）。
func Parse(content string) []Entry {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	entries := make([]Entry, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.Compare(trimmed, ``) == 0:
			entries = append(entries, Entry{Raw: line})
		case strings.HasPrefix(trimmed, `#`):
			entries = append(entries, Entry{Comment: true, Raw: line})
		default:
			key, value := splitLine(trimmed)
			if strings.Compare(key, ``) == 0 {
				entries = append(entries, Entry{Comment: true, Raw: line})
				continue
			}
			entries = append(entries, Entry{Key: key, Value: value, Raw: line})
		}
	}
	return entries
}

// Lookup 从 .env 文本中取某个键的值（不存在返回空串与 false）。
func Lookup(content, key string) (string, bool) {
	for _, item := range Parse(content) {
		if strings.Compare(item.Key, key) == 0 {
			return item.Value, true
		}
	}
	return ``, false
}

// Keys 返回 .env 中出现的所有键（升序，去重）。
func Keys(content string) []string {
	seen := map[string]struct{}{}
	for _, item := range Parse(content) {
		if strings.Compare(item.Key, ``) != 0 {
			seen[item.Key] = struct{}{}
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// rawLineComposeSafe 判断 .env 原始行按 docker compose 解析后是否与面板取值一致。
// 双引号值里的裸 $（非 $$ / \$）会被 compose 插值；未加引号的 $ 同样会被插值。
// 单引号值 compose 不做插值，视为安全。
func rawLineComposeSafe(raw string) bool {
	line := strings.TrimSpace(raw)
	line = strings.TrimPrefix(line, `export `)
	idx := strings.Index(line, `=`)
	if idx < 0 {
		return false
	}
	value := strings.TrimSpace(line[idx+1:])
	if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
		return true
	}
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		inner := value[1 : len(value)-1]
		for i := 0; i < len(inner); i++ {
			switch inner[i] {
			case '\\':
				i++
			case '$':
				if i+1 < len(inner) && inner[i+1] == '$' {
					i++
					continue
				}
				return false
			}
		}
		return true
	}
	return !strings.Contains(value, `$`)
}

// Merge 把 kv 合并进已有 .env 文本：
// 同名键就地覆盖，缺失键追加到末尾，已有注释 / 空行 / 未知键原样保留。
// 返回合并后的文本与本次写入的键（升序）。
func Merge(existing string, kv map[string]string) (string, []string) {
	keys := sortedVarKeys(kv)
	written := make([]string, 0, len(keys))
	remaining := make(map[string]string, len(keys))
	for _, key := range keys {
		remaining[key] = kv[key]
	}
	lines := make([]string, 0, len(keys))
	for _, item := range Parse(existing) {
		if strings.Compare(item.Key, ``) == 0 {
			lines = append(lines, item.Raw)
			continue
		}
		value, ok := remaining[item.Key]
		if !ok {
			lines = append(lines, item.Raw)
			continue
		}
		delete(remaining, item.Key)
		// 已存在且值相同且 compose 语义安全：原样保留，保住用户写的注释与排版。
		// 旧版本写出的双引号值未转义 $（如 "p@ss$word"）会被 compose 当作插值，
		// 必须按新规范重写为 "p@ss$$word"，否则面板与容器读到不同取值。
		if strings.Compare(item.Value, value) == 0 && rawLineComposeSafe(item.Raw) {
			lines = append(lines, item.Raw)
			continue
		}
		lines = append(lines, Format(item.Key, value))
		written = append(written, item.Key)
	}
	for _, key := range keys {
		value, ok := remaining[key]
		if !ok {
			continue
		}
		lines = append(lines, Format(key, value))
		written = append(written, key)
	}
	sort.Strings(written)
	return trimBlankEnds(lines), written
}

// WriteFile 按统一规范写入 .env（合并已有条目，保留注释与顺序）。
func WriteFile(path, existing string, kv map[string]string) ([]string, error) {
	content, written := Merge(existing, kv)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return nil, err
	}
	return written, nil
}

// WriteExample 生成 .env.example（KEY= 脱敏模板，仅首次生成，已存在时不动）。
func WriteExample(path string, kv map[string]string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	keys := sortedVarKeys(kv)
	var sb strings.Builder
	sb.WriteString(ExampleHeader + "\n# 真实值见同目录 " + FileName + "（明文），本文件仅用于说明需要哪些变量\n")
	for _, key := range keys {
		sb.WriteString(key + "=\n")
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

// Validate 校验 .env 文本大小（超限给出可读错误）。
func Validate(content string) error {
	if len(content) > MaxBytes {
		return fmt.Errorf(`.env 内容过大（上限 %d 字节）`, MaxBytes)
	}
	return nil
}

// sortedVarKeys 返回非空键的升序列表。
func sortedVarKeys(kv map[string]string) []string {
	keys := make([]string, 0, len(kv))
	for key := range kv {
		if strings.Compare(strings.TrimSpace(key), ``) != 0 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}
