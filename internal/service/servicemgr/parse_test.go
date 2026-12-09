package servicemgr

import (
	"reflect"
	"strings"
	"testing"
)

// parse_test.go 词法切分与块树解析测试（nginx 与 caddy 两种模式）。

func TestTokenizeConfNginxMode(t *testing.T) {
	// nginx 语义：换行不结束指令，分号显式结束
	got := tokenizeConf("server {\n listen 80; # 注释\n root \"/var/www html\";\n}", false)
	want := []string{`server`, `{`, `listen`, `80`, `;`, `root`, `/var/www html`, `;`, `}`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokenize 结果不符\n got=%#v\nwant=%#v", got, want)
	}
}

func TestTokenizeConfCaddyMode(t *testing.T) {
	// caddy 语义：换行等价分号（含空行/注释行产生的空指令），# 注释剥离
	got := tokenizeConf("example.com {\n\troot * /srv\n\t# 注释\n}", true)
	want := []string{`example.com`, `{`, `;`, `root`, `*`, `/srv`, `;`, `;`, `}`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokenize 结果不符\n got=%#v\nwant=%#v", got, want)
	}
}

func TestTokenizeConfQuotesAndBraces(t *testing.T) {
	// 引号内容含分隔符时作为整体；大括号/分号独立成 token
	got := tokenizeConf(`name "a b{c};d";`, false)
	want := []string{`name`, `a b{c};d`, `;`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokenize 结果不符\n got=%#v\nwant=%#v", got, want)
	}
}

func TestParseBlocksNesting(t *testing.T) {
	// upstream 与 server 均位于 http 块内
	blocks := parseBlocks("http {\n server {\n listen 80;\n }\n upstream x { server 1.1.1.1:80; }\n}", false)
	if len(blocks) != 1 {
		t.Fatalf("顶层块数应为 1，实际 %d", len(blocks))
	}
	http := blocks[0]
	if strings.Compare(http.name, `http`) != 0 || len(http.blocks) != 2 {
		t.Fatalf("http 块应含 2 个子块: %+v", http)
	}
	server, upstream := http.blocks[0], http.blocks[1]
	if strings.Compare(server.name, `server`) != 0 {
		t.Fatalf("第一个子块应为 server: %s", server.name)
	}
	if got := server.lines; !reflect.DeepEqual(got, []string{`listen 80`}) {
		t.Fatalf("server 块指令行不符: %#v", got)
	}
	if strings.Compare(upstream.name, `upstream`) != 0 || !reflect.DeepEqual(upstream.args, []string{`x`}) {
		t.Fatalf("upstream 块名/参数不符: name=%s args=%#v", upstream.name, upstream.args)
	}
	if !reflect.DeepEqual(upstream.lines, []string{`server 1.1.1.1:80`}) {
		t.Fatalf("upstream 指令行不符: %#v", upstream.lines)
	}
}

func TestParseBlocksCaddyNewlineSemicolon(t *testing.T) {
	// caddy：换行即指令结束，指令按行切分
	blocks := parseBlocks("site.com {\nroot * /srv\nreverse_proxy 127.0.0.1:8080\n}", true)
	if len(blocks) != 1 || strings.Compare(blocks[0].name, `site.com`) != 0 {
		t.Fatalf("顶层块解析不符: %+v", blocks)
	}
	want := []string{`root * /srv`, `reverse_proxy 127.0.0.1:8080`}
	if !reflect.DeepEqual(blocks[0].lines, want) {
		t.Fatalf("caddy 指令行不符: %#v", blocks[0].lines)
	}
}

func TestParseBlocksUnbalancedClose(t *testing.T) {
	// 多余的 } 不应 panic，栈触底即停
	if blocks := parseBlocks("a { b; }\n}", false); len(blocks) != 1 {
		t.Fatalf("应忽略多余的右括号，实际块数 %d", len(blocks))
	}
}

func TestParseBlocksBlockNameLowercased(t *testing.T) {
	// 块名统一小写（server/Server 均识别），参数保留原样
	blocks := parseBlocks("SERVER Name1 {\n listen 80;\n}", false)
	if len(blocks) != 1 || strings.Compare(blocks[0].name, `server`) != 0 {
		t.Fatalf("块名应小写化: %+v", blocks)
	}
	if !reflect.DeepEqual(blocks[0].args, []string{`Name1`}) {
		t.Fatalf("块参数不应改动: %#v", blocks[0].args)
	}
}

func TestAppendUnique(t *testing.T) {
	list := []string{}
	list = appendUnique(list, `a`)
	list = appendUnique(list, ` a `) // 去重含空白归一
	list = appendUnique(list, ``)    // 空值跳过
	list = appendUnique(list, `b`)
	want := []string{`a`, `b`}
	if !reflect.DeepEqual(list, want) {
		t.Fatalf("appendUnique 结果不符: %#v", list)
	}
}
