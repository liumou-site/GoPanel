// common_fake_test.go 常见隐患体检的测试脚手架（与 common_test.go 分文件，
// 单文件行数上限 300 是硬约束，断言多了就得对半拆，别贴着上限堆）。
package systemcheck

import (
	"errors"
	"testing"
)

// filesProbe 构造按路径返回内容的 probe；文件不在表里即视为不存在。
func filesProbe(files map[string]string) *probe {
	p := fakeProbe(nil)
	p.ReadFile = func(path string) (string, error) {
		if content, ok := files[path]; ok {
			return content, nil
		}
		return ``, errors.New(`not found`)
	}
	return p
}

// commandsProbe 让 Run 按「命令名 + 首参数」返回固定输出（未登记即空串）。
func commandsProbe(filename string, outputs map[string]string) *probe {
	p := filesProbe(map[string]string{`/proc`: ``})
	p.Run = func(name string, args ...string) string {
		key := name
		if len(args) > 0 {
			key += ` ` + args[0]
		}
		return outputs[key]
	}
	_ = filename
	return p
}

// withRun 给 probe 挂上命令输出（map 的 key 为「命令 首参数」）。
func withRun(p *probe, outputs map[string]string) *probe {
	p.Run = func(name string, args ...string) string {
		key := name
		if len(args) > 0 {
			key += ` ` + args[0]
		}
		return outputs[key]
	}
	return p
}

// singleItem 断言只产出一条 item 并返回它。
func singleItem(t *testing.T, items []*Item) *Item {
	t.Helper()
	if len(items) != 1 {
		t.Fatalf(`期望 1 条体检项，实际 %d 条：%+v`, len(items), items)
	}
	return items[0]
}
