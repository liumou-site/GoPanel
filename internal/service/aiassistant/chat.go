package aiassistant

import (
	"context"
	"fmt"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

const (
	maxContextChars    = 16000 // 附加上下文总字符预算
	maxMessageChars    = 8000  // 单条历史消息上限
	maxHistoryMessages = 20
	maxBufferedAnswer  = 64 << 10 // 后端仅保留用于命令提取的有界缓冲
	maxToolRounds      = 3        // 一次对话最多执行的「工具调用 → 结果回填」轮数
)

// ChatOptions 一次流式对话的输入（收成结构体以控制参数数量）。
type ChatOptions struct {
	Config  *ResolvedConfig
	Request *aidata.ChatRequest
	UserID  string
	Meta    AuditMeta // 审计元数据（直控执行命令时写操作日志用）
	Emit    func(aidata.StreamEvent) error
}

// Chat 编排一次流式对话：组装消息 → 声明工具 → 「流式转发 → 工具执行 → 结果回填」
// 循环 → 流末提取命令并签发审批凭证。
//
// 工具调用受权限开关控制（见 tools_def.go）：开关关闭时不上报工具，
// 模型只能基于上下文回答；上游不支持 tools 参数时自动降级为纯对话。
func (s *Service) Chat(ctx context.Context, opts ChatOptions) error {
	emit, rc, req := opts.Emit, opts.Config, opts.Request
	if rc == nil || req == nil || emit == nil {
		return fmt.Errorf(`%w：对话参数不完整`, ErrInvalidInput)
	}
	messages := s.buildMessages(req)
	tools := s.ToolDefs()
	usage := &aidata.Usage{}
	for round := 0; ; round++ {
		answer, calls, roundUsage, err := s.streamChat(ctx, streamChatParams{
			rc: rc, messages: messages, tools: tools, emit: emit,
		})
		if err != nil {
			// 上游不支持 function calling：去掉工具声明降级重试一次
			if len(tools) > 0 && isBadRequest(err) {
				tools = nil
				continue
			}
			return emit(errorEvent(redact(`AI 服务调用失败：`+err.Error(), rc.APIKey)))
		}
		if roundUsage != nil {
			usage = roundUsage
		}
		if len(calls) == 0 {
			if commands := signApprovals(opts.UserID, parseCommands(answer)); len(commands) > 0 {
				if err = emit(aidata.StreamEvent{Type: `commands`, Commands: commands}); err != nil {
					return err
				}
				if _, direct := s.viewAvailability(); direct {
					if err = s.autoRunCommands(opts, commands); err != nil {
						return err
					}
				}
			}
			return emit(aidata.StreamEvent{Type: `done`, Usage: usage})
		}
		if round+1 >= maxToolRounds {
			_ = emit(aidata.StreamEvent{Type: `tool`, Tool: `limit`, Text: `已达到工具调用轮次上限，剩余调用已忽略`})
			break
		}
		next, err := s.runToolCalls(opts.UserID, emit, messages, calls)
		if err != nil {
			return err
		}
		messages = next
	}
	return emit(aidata.StreamEvent{Type: `done`, Usage: usage})
}

// autoRunCommands 直控模式：逐条自动执行刚给出的命令建议（危险命令守卫、
// 超时与审计照常生效，审批凭证被消费以防重复执行），结果以 exec 事件回传，
// 前端把对应命令卡片直接置为结果态。
func (s *Service) autoRunCommands(opts ChatOptions, commands []aidata.CommandSuggestion) error {
	for _, cmd := range commands {
		result := s.ExecuteDirect(opts.UserID, &aidata.ExecuteCommandRequest{
			ApprovalID: cmd.ApprovalID, Cmd: cmd.Cmd, Cwd: cmd.Cwd,
		}, opts.Meta)
		if err := opts.Emit(aidata.StreamEvent{
			Type: `exec`, ApprovalID: cmd.ApprovalID, Cmd: cmd.Cmd, Result: result,
		}); err != nil {
			return err
		}
	}
	return nil
}

// runToolCalls 执行一轮工具调用并把结果回填进消息序列。
func (s *Service) runToolCalls(userID string, emit func(aidata.StreamEvent) error,
	messages []aidata.UpstreamMessage, calls []aidata.UpstreamToolCall,
) ([]aidata.UpstreamMessage, error) {
	withCalls := make([]aidata.UpstreamMessage, len(messages), len(messages)+len(calls)+1)
	copy(withCalls, messages)
	withCalls = append(withCalls, aidata.UpstreamMessage{Role: `assistant`, ToolCalls: calls})
	for _, call := range calls {
		display, result, failed, err := s.ExecuteToolCall(userID, call.Function.Name, call.Function.Arguments)
		if err != nil {
			display, result = toolDisplay(call.Function.Name, call.Function.Arguments), toolErrorJSON(err)
		} else if failed {
			display += `（失败）`
		}
		if err = emit(aidata.StreamEvent{Type: `tool`, Tool: call.Function.Name, Text: display}); err != nil {
			return nil, err
		}
		withCalls = append(withCalls, aidata.UpstreamMessage{
			Role: `tool`, Content: result, ToolCallID: call.ID,
		})
	}
	return withCalls, nil
}

func errorEvent(message string) aidata.StreamEvent {
	return aidata.StreamEvent{Type: `error`, Message: message}
}
