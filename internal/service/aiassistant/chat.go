package aiassistant

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

const (
	maxContextChars    = 16000 // 附加上下文总字符预算
	maxMessageChars    = 8000  // 单条历史消息上限
	maxHistoryMessages = 20
	maxBufferedAnswer  = 64 << 10 // 后端仅保留用于命令提取的有界缓冲
	maxStreamBytes     = 16 << 20
	maxStreamLine      = 1 << 20
	maxToolRounds      = 3 // 一次对话最多执行的「工具调用 → 结果回填」轮数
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
		body, err := json.Marshal(aidata.UpstreamChatRequest{
			Model: rc.Model, Messages: messages, Stream: true, Tools: tools,
		})
		if err != nil {
			return emit(errorEvent(`构造对话请求失败：` + err.Error()))
		}
		resp, err := doUpstream(ctx, upstreamRequest{
			Method: http.MethodPost, URL: rc.BaseURL + `/chat/completions`,
			APIKey: rc.APIKey, Body: body, Timeout: 0,
		})
		if err != nil {
			return emit(errorEvent(redact(`连接 AI 服务失败：`+err.Error(), rc.APIKey)))
		}
		if resp == nil {
			return emit(errorEvent(redact(`连接 AI 服务失败：响应为空`, rc.APIKey)))
		}
		if resp.StatusCode == http.StatusBadRequest && len(tools) > 0 {
			// 上游不支持 function calling：去掉工具声明降级重试一次
			_ = resp.Body.Close()
			tools = nil
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
			_ = resp.Body.Close()
			return emit(errorEvent(redact(summarizeUpstream(resp.StatusCode, raw, rc.APIKey).Error(), rc.APIKey)))
		}
		answer, calls, roundUsage, err := readStream(resp.Body, emit)
		_ = resp.Body.Close()
		if err != nil {
			return emit(errorEvent(redact(err.Error(), rc.APIKey)))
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

// readStream 逐行解析上游 data: 帧：文本增量转发为 delta 事件并缓冲有界全文；
// 工具调用分片按 Index 聚合（不转发给前端，由调用方统一执行）。
func readStream(body io.Reader, emit func(aidata.StreamEvent) error) (string, []aidata.UpstreamToolCall, *aidata.Usage, error) {
	reader := bufio.NewReaderSize(io.LimitReader(body, maxStreamBytes), 64<<10)
	var answer strings.Builder
	var usage *aidata.Usage
	pending := map[int]*aidata.UpstreamToolCall{}
	maxIndex := -1
	for {
		line, readErr := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		if line != `` && len(line) < maxStreamLine && strings.HasPrefix(line, `data:`) {
			data := strings.TrimSpace(strings.TrimPrefix(line, `data:`))
			if data == `[DONE]` {
				break
			}
			chunk := &aidata.UpstreamChatChunk{}
			if json.Unmarshal([]byte(data), chunk) == nil {
				if chunk.Error != nil {
					return answer.String(), nil, usage, fmt.Errorf(`AI 服务返回错误：%s`, chunk.Error.Message)
				}
				if chunk.Usage != nil {
					usage = chunk.Usage
				}
				for _, choice := range chunk.Choices {
					if choice.Delta.Content != `` {
						if answer.Len() < maxBufferedAnswer {
							answer.WriteString(choice.Delta.Content)
						}
						if err := emit(aidata.StreamEvent{Type: `delta`, Text: choice.Delta.Content}); err != nil {
							return answer.String(), nil, usage, err
						}
					}
					for _, part := range choice.Delta.ToolCalls {
						entry := pending[part.Index]
						if entry == nil {
							entry = &aidata.UpstreamToolCall{Type: `function`}
							pending[part.Index] = entry
							if part.Index > maxIndex {
								maxIndex = part.Index
							}
						}
						if part.ID != `` {
							entry.ID = part.ID
						}
						if part.Function.Name != `` {
							entry.Function.Name = part.Function.Name
						}
						entry.Function.Arguments += part.Function.Arguments
					}
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return answer.String(), nil, usage, fmt.Errorf(`读取 AI 响应流失败：%w`, readErr)
		}
	}
	calls := make([]aidata.UpstreamToolCall, 0, len(pending))
	for i := 0; i <= maxIndex; i++ {
		if call := pending[i]; call != nil && call.ID != `` && call.Function.Name != `` {
			calls = append(calls, *call)
		}
	}
	return answer.String(), calls, usage, nil
}

func errorEvent(message string) aidata.StreamEvent {
	return aidata.StreamEvent{Type: `error`, Message: message}
}
