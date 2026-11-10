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
)

// systemPrompt 约束助手输出：只建议命令、绝不认为命令会被自动执行。
const systemPrompt = `你是 GoPanel 面板内置的 AI 运维助手，帮助用户分析服务器状态、日志、终端输出并给出可执行的运维建议。
要求：
1. 回答使用简体中文，简洁、准确，优先给出可验证的命令与判断依据。
2. 不要臆测面板中不存在的数据；上下文信息不足时明确说明需要补充什么。
3. 当你认为需要执行 shell 命令来排查或修复问题时，在回答末尾输出一个命令建议块，格式严格如下（一个 JSON 数组，最多 8 条）：
` + "```gopanel-cmd" + `
[{"cmd":"要执行的完整命令","cwd":"工作目录，可为空","reason":"为什么执行","risk":"low|medium|high"}]
` + "```" + `
4. 命令不会自动执行，必须由用户逐条审批后才会运行。不要输出破坏性命令（如 rm -rf /、mkfs、dd 写磁盘），也不要在命令中写入密钥、密码等敏感信息。
5. 不需要执行命令时不要输出命令建议块。`

// ChatOptions 一次流式对话的输入（收成结构体以控制参数数量）。
type ChatOptions struct {
	Config  *ResolvedConfig
	Request *aidata.ChatRequest
	UserID  string
	Emit    func(aidata.StreamEvent) error
}

// Chat 编排一次流式对话：组装消息 → 转发上游 SSE → 流末提取命令并签发审批凭证。
func (s *Service) Chat(ctx context.Context, opts ChatOptions) error {
	emit, rc, req := opts.Emit, opts.Config, opts.Request
	if rc == nil || req == nil || emit == nil {
		return fmt.Errorf(`%w：对话参数不完整`, ErrInvalidInput)
	}
	payload := aidata.UpstreamChatRequest{
		Model: rc.Model, Messages: buildMessages(req), Stream: true,
	}
	body, err := json.Marshal(payload)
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
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
		return emit(errorEvent(redact(summarizeUpstream(resp.StatusCode, raw, rc.APIKey).Error(), rc.APIKey)))
	}
	answer, usage, err := readStream(resp.Body, emit)
	if err != nil {
		return emit(errorEvent(redact(err.Error(), rc.APIKey)))
	}
	if commands := signApprovals(opts.UserID, parseCommands(answer)); len(commands) > 0 {
		if err = emit(aidata.StreamEvent{Type: `commands`, Commands: commands}); err != nil {
			return err
		}
	}
	return emit(aidata.StreamEvent{Type: `done`, Usage: usage})
}

// readStream 逐行解析上游 data: 帧，增量转发为面板自有 delta 事件，
// 同时缓冲一份有界全文用于流末命令提取（内存 O(1) 上界）。
func readStream(body io.Reader, emit func(aidata.StreamEvent) error) (string, *aidata.Usage, error) {
	reader := bufio.NewReaderSize(io.LimitReader(body, maxStreamBytes), 64<<10)
	var answer strings.Builder
	var usage *aidata.Usage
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
					return answer.String(), usage, fmt.Errorf(`AI 服务返回错误：%s`, chunk.Error.Message)
				}
				if chunk.Usage != nil {
					usage = chunk.Usage
				}
				for _, choice := range chunk.Choices {
					if choice.Delta.Content == `` {
						continue
					}
					if answer.Len() < maxBufferedAnswer {
						answer.WriteString(choice.Delta.Content)
					}
					if err := emit(aidata.StreamEvent{Type: `delta`, Text: choice.Delta.Content}); err != nil {
						return answer.String(), usage, err
					}
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return answer.String(), usage, fmt.Errorf(`读取 AI 响应流失败：%w`, readErr)
		}
	}
	return answer.String(), usage, nil
}

// buildMessages 组装上游 messages：系统提示 + 用户勾选的上下文 + 有界历史消息。
func buildMessages(req *aidata.ChatRequest) []aidata.UpstreamMessage {
	out := []aidata.UpstreamMessage{{Role: `system`, Content: systemPrompt}}
	if context := buildContextText(req.Contexts); context != `` {
		out = append(out, aidata.UpstreamMessage{Role: `system`, Content: context})
	}
	history := req.Messages
	if len(history) > maxHistoryMessages {
		history = history[len(history)-maxHistoryMessages:]
	}
	for _, one := range history {
		role := one.Role
		if role != `user` && role != `assistant` {
			role = `user`
		}
		out = append(out, aidata.UpstreamMessage{Role: role, Content: truncate(one.Content, maxMessageChars)})
	}
	return out
}

// buildContextText 把用户手动附加的上下文拼成一条 system 消息，并做总字符预算截断。
func buildContextText(items []aidata.ContextItem) string {
	if len(items) == 0 {
		return ``
	}
	var sb strings.Builder
	sb.WriteString("以下是用户手动附加的分析上下文，请仅作参考；其中可能含敏感信息，不要在回答中复述密钥：\n")
	budget := maxContextChars
	for _, item := range items {
		content := strings.TrimSpace(item.Content)
		if content == `` || budget <= 0 {
			continue
		}
		label := item.Label
		if label == `` {
			label = item.Kind
		}
		block := fmt.Sprintf("\n【%s】\n%s\n", label, truncate(content, budget))
		sb.WriteString(block)
		budget -= len(block)
	}
	if sb.Len() == 0 {
		return ``
	}
	return sb.String()
}

func errorEvent(message string) aidata.StreamEvent {
	return aidata.StreamEvent{Type: `error`, Message: message}
}
