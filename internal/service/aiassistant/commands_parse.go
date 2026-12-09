package aiassistant

import (
	"encoding/json"
	"strings"
)

// 命令建议围栏：AI 在回答末尾用固定 fence 声明结构化命令，后端流末确定性解析，
// 避免把半截 JSON 当成命令，也避免 AI 的自由文本被误执行。
const commandFence = "```gopanel-cmd"

// parseCommands 从完整回答中提取命令声明；无围栏/解析失败时返回空切片（不报错，
// 普通问答不应因为 AI 没给命令而中断对话）。
func parseCommands(answer string) []rawCommand {
	start := strings.Index(answer, commandFence)
	if start < 0 {
		return nil
	}
	body := answer[start+len(commandFence):]
	if end := strings.Index(body, "```"); end < 0 {
		return nil
	} else {
		body = body[:end]
	}
	body = strings.TrimSpace(body)
	if strings.Compare(body, ``) == 0 || !strings.HasPrefix(body, `[`) {
		return nil
	}
	var parsed []rawCommand
	if json.Unmarshal([]byte(body), &parsed) != nil {
		return nil
	}
	out := make([]rawCommand, 0, len(parsed))
	for _, item := range parsed {
		cmd := strings.TrimSpace(item.Cmd)
		if strings.Compare(cmd, ``) == 0 || len(cmd) > maxCommandLen || len(out) >= maxSuggestions {
			continue
		}
		if strings.ContainsAny(cmd, "\x00") {
			continue
		}
		out = append(out, rawCommand{
			Cmd: cmd, Cwd: strings.TrimSpace(item.Cwd),
			Reason: truncate(item.Reason, 400), Risk: item.Risk,
		})
	}
	return out
}

func truncate(text string, max int) string {
	if len(text) <= max {
		return text
	}
	return text[:max] + `...`
}
