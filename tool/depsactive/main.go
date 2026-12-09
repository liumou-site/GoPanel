// depsactive 对 go.mod 的直接依赖做一次零网络「活跃度」体检。
//
// 用途：本项目要求依赖全部为近半年活跃的主流库（见 docs/smoke-checklist.md
// 「依赖活跃度」一条）。本工具把 **伪版本**（v0.0.0-YYYYMMDDHHMMSS-<hash>）
// 里的时间戳提出来，把超过阈值的直接依赖打印出来提示人工复核。
//
// 用法：
//
//	go run ./tool/depsactive [-go-mod go.mod] [-max-age 365]
//
// 判定口径：
//   - 只统计 require 的**直接**依赖（跳过 indirect）；
//   - 只有伪版本能确定日期，正式 tag 版本不联网探测、不猜日期；
//   - 本工具是**提示性**体检，不判失败（0 退出）——活动度最终要人工判断。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// pseudoVersionRe 匹配 Go 伪版本号，如 v0.0.0-20260908205506-ab12cd34ef56。
var pseudoVersionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+-(\d{14})-[0-9a-f]{12}$`)

// requireLineRe 匹配 require 行：模块路径 + 版本 +（可选）// indirect。
var requireLineRe = regexp.MustCompile(`^\s*(\S+)\s+(v\S+)(?:\s+//\s*indirect)?\s*$`)

type dep struct {
	module     string
	version    string
	indirect   bool
	commitTime time.Time
}

func main() {
	goModPath := flag.String("go-mod", "go.mod", "go.mod 路径")
	maxAge := flag.Int("max-age", 365, "距今天数超过该值即提示复核")
	flag.Parse()

	deps, err := parseGoMod(*goModPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "depsactive: 读取 %s 失败: %v\n", *goModPath, err)
		os.Exit(2)
	}

	now := time.Now()
	direct, dated := 0, 0
	var stale []dep
	for _, d := range deps {
		if d.indirect {
			continue
		}
		direct++
		if d.commitTime.IsZero() {
			continue
		}
		dated++
		if days := int(now.Sub(d.commitTime).Hours() / 24); days > *maxAge {
			stale = append(stale, d)
		}
	}

	sort.Slice(stale, func(i, j int) bool { return stale[i].module < stale[j].module })

	_, _ = fmt.Fprintf(os.Stdout, "depsactive: %s 直接依赖 %d 个，其中 %d 个可由伪版本判定日期（阈值 %d 天）\n",
		*goModPath, direct, dated, *maxAge)
	if len(stale) == 0 {
		_, _ = fmt.Fprintln(os.Stdout, "depsactive: 无需复核")
		return
	}
	_, _ = fmt.Fprintf(os.Stdout, "depsactive: %d 个直接依赖超过 %d 天未更新，请人工复核：\n", len(stale), *maxAge)
	for _, d := range stale {
		_, _ = fmt.Fprintf(os.Stdout, "  %s %s（%s）\n", d.module, d.version, d.commitTime.Format("2006-01-02"))
	}
}

// parseGoMod 解析 go.mod 的 require 段（含 require 块与单行 require）。
func parseGoMod(path string) ([]dep, error) {
	// #nosec G304 -- 开发期检查工具，路径来自命令行参数（go.mod）
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var (
		deps    []dep
		inBlock bool
	)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.Compare(line, "") == 0, strings.HasPrefix(line, "//"):
			continue
		case strings.HasPrefix(line, "require ("):
			inBlock = true
			continue
		case inBlock && strings.Compare(line, ")") == 0:
			inBlock = false
			continue
		case strings.HasPrefix(line, "require "):
			line = strings.TrimSpace(strings.TrimPrefix(line, "require "))
		case !inBlock:
			continue
		}
		if d, ok := parseRequireLine(line); ok {
			deps = append(deps, d)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return deps, nil
}

// parseRequireLine 解析一行 require 条目；仅伪版本能确定日期。
func parseRequireLine(line string) (dep, bool) {
	indirect := strings.Contains(line, "// indirect")
	if i := strings.Index(line, "//"); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	m := requireLineRe.FindStringSubmatch(line)
	if m == nil {
		return dep{}, false
	}
	d := dep{module: m[1], version: m[2], indirect: indirect}
	if mm := pseudoVersionRe.FindStringSubmatch(d.version); mm != nil {
		if ts, err := time.ParseInLocation("20060102150405", mm[1], time.UTC); err == nil {
			d.commitTime = ts
		}
	}
	return d, true
}
