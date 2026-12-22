// store_template_vars.go 商店模板变量插值：与 docker compose 变量语法保持一致。
//
// 支持 ${VAR}、${VAR:-default}、${VAR-default}、${VAR:?err}、${VAR?err}、
// ${VAR:+alt}、${VAR+alt}、$$（字面量 $）；可选支持裸 $VAR（渠道镜像预览）。
// 变量值本身还可以继续引用其他变量（嵌套展开，带深度与循环保护）。
package service

import "strings"

// storeTemplateMaxDepth 嵌套变量展开最大深度（防循环引用）
const storeTemplateMaxDepth = 16

type storeTemplateEvaluator struct {
	vars           map[string]string
	allowBare      bool
	used           map[string]bool
	unresolved     []string
	unresolvedSeen map[string]bool
	stack          map[string]bool
}

// expandStoreTemplate 展开模板变量，返回渲染结果、实际用到取值的变量集合、
// 以及求值过程中确实缺失的变量名（去重保序）。
func expandStoreTemplate(text string, vars map[string]string, allowBare bool) (string, map[string]bool, []string) {
	e := &storeTemplateEvaluator{
		vars:           vars,
		allowBare:      allowBare,
		used:           map[string]bool{},
		unresolved:     make([]string, 0),
		unresolvedSeen: map[string]bool{},
		stack:          map[string]bool{},
	}
	return e.expand(text, 0), e.used, e.unresolved
}

func (e *storeTemplateEvaluator) markUnresolved(name string) {
	if strings.Compare(name, ``) == 0 || e.unresolvedSeen[name] {
		return
	}
	e.unresolvedSeen[name] = true
	e.unresolved = append(e.unresolved, name)
}

func (e *storeTemplateEvaluator) expand(text string, depth int) string {
	if strings.Compare(text, ``) == 0 || depth > storeTemplateMaxDepth {
		return ``
	}
	var sb strings.Builder
	sb.Grow(len(text))
	for i := 0; i < len(text); {
		if text[i] != '$' {
			sb.WriteByte(text[i])
			i++
			continue
		}
		if i+1 < len(text) && text[i+1] == '$' {
			// 保留 $$：RenderStoreTemplate 渲染结果还会写回 compose，
			// $$ 由 docker compose 自己还原成字面量 $（如 healthcheck 脚本里的 $$）。
			sb.WriteString(`$$`)
			i += 2
			continue
		}
		if i+1 < len(text) && text[i+1] == '{' {
			end := matchStoreBracedEnd(text, i+2)
			if end < 0 {
				sb.WriteByte('$')
				i++
				continue
			}
			sb.WriteString(e.evalBraced(text[i+2:end], depth))
			i = end + 1
			continue
		}
		if e.allowBare {
			if name, n := readStoreVarName(text[i+1:]); n > 0 {
				sb.WriteString(e.evalPlainVar(name, depth))
				i += 1 + n
				continue
			}
		}
		sb.WriteByte('$')
		i++
	}
	return sb.String()
}

// evalBraced 求值 ${...} 内部表达式；格式不合法时原样保留。
func (e *storeTemplateEvaluator) evalBraced(expr string, depth int) string {
	name, n := readStoreVarName(expr)
	if n == 0 {
		return `${` + expr + `}`
	}
	tail := expr[n:]
	if strings.Compare(tail, ``) == 0 {
		return e.evalPlainVar(name, depth)
	}
	op, rest := splitStoreBracedOperator(tail)
	if strings.Compare(op, ``) == 0 {
		return `${` + expr + `}`
	}
	value, present := e.vars[name]
	nonEmpty := present && strings.Compare(strings.TrimSpace(value), ``) != 0
	switch op {
	case `:-`:
		if nonEmpty {
			return e.evalVarValue(name, value, depth)
		}
		return e.expand(rest, depth+1)
	case `-`:
		if present {
			return e.evalVarValue(name, value, depth)
		}
		return e.expand(rest, depth+1)
	case `:?`:
		if nonEmpty {
			return e.evalVarValue(name, value, depth)
		}
		e.markUnresolved(name)
		return ``
	case `?`:
		if present {
			return e.evalVarValue(name, value, depth)
		}
		e.markUnresolved(name)
		return ``
	case `:+`:
		if nonEmpty {
			return e.expand(rest, depth+1)
		}
		return ``
	case `+`:
		if present {
			return e.expand(rest, depth+1)
		}
		return ``
	}
	return `${` + expr + `}`
}

// evalPlainVar 求值 ${VAR} / $VAR：缺失或空白时记为未解析并输出空串。
func (e *storeTemplateEvaluator) evalPlainVar(name string, depth int) string {
	value, present := e.vars[name]
	if !present || strings.Compare(strings.TrimSpace(value), ``) == 0 {
		e.markUnresolved(name)
		return ``
	}
	return e.evalVarValue(name, value, depth)
}

// evalVarValue 展开变量取值（值内可继续引用其他变量），并记录实际使用到的键。
func (e *storeTemplateEvaluator) evalVarValue(name, value string, depth int) string {
	if e.stack[name] {
		// 循环引用保留占位而不是吞成空串，便于在地址预览里暴露问题
		return `${` + name + `}`
	}
	e.stack[name] = true
	e.used[name] = true
	expanded := e.expand(value, depth+1)
	delete(e.stack, name)
	return expanded
}

// splitStoreBracedOperator 拆分变量名后的操作符与参数（先匹配带冒号的形式）。
func splitStoreBracedOperator(tail string) (string, string) {
	for _, op := range []string{`:-`, `:?`, `:+`, `-`, `?`, `+`} {
		if strings.HasPrefix(tail, op) {
			return op, tail[len(op):]
		}
	}
	return ``, ``
}

// readStoreVarName 读取变量名（字母或下划线开头，仅字母数字下划线）。
func readStoreVarName(text string) (string, int) {
	if len(text) == 0 || !isStoreVarStart(text[0]) {
		return ``, 0
	}
	i := 1
	for i < len(text) && isStoreVarPart(text[i]) {
		i++
	}
	return text[:i], i
}

func isStoreVarStart(ch byte) bool {
	return ch == '_' || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

func isStoreVarPart(ch byte) bool {
	return isStoreVarStart(ch) || (ch >= '0' && ch <= '9')
}

// matchStoreBracedEnd 返回与起始 ${ 配对的 } 下标，支持嵌套 ${...}。
func matchStoreBracedEnd(text string, start int) int {
	depth := 1
	for i := start; i < len(text); i++ {
		if text[i] == '$' && i+1 < len(text) && text[i+1] == '{' {
			depth++
			i++
			continue
		}
		if text[i] == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
