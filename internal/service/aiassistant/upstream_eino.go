package aiassistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	einoopenai "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// newChatModel 用 Eino 的 OpenAI 兼容组件构建一次对话模型。
// DeepSeek / 小米 MiMo / 自定义中转都走同一套 OpenAI 协议，差异只在 BaseURL 与 APIKey。
func newChatModel(ctx context.Context, rc *ResolvedConfig,
	tools []aidata.UpstreamTool,
) (model.ToolCallingChatModel, error) {
	if rc == nil {
		return nil, fmt.Errorf(`%w：模型配置为空`, ErrInvalidInput)
	}
	client := httpx.Client(streamTimeout)
	if rc.Provider == aidata.ProviderCustom {
		client = httpx.SafeClient(streamTimeout)
	}
	cm, err := einoopenai.NewChatModel(ctx, &einoopenai.ChatModelConfig{
		APIKey:  rc.APIKey,
		BaseURL: rc.BaseURL,
		Model:   rc.Model,
		// HTTPClient 一经设置 Timeout 即失效，因此把超时设在 client 上；
		// Transport 经 httpx 走面板「代理地址」设置（每请求动态生效）。
		HTTPClient: client,
	})
	if err != nil {
		return nil, fmt.Errorf(`初始化 AI 模型失败：%w`, err)
	}
	if len(tools) == 0 {
		return cm, nil
	}
	infos, err := toToolInfos(tools)
	if err != nil {
		return nil, err
	}
	bound, err := cm.WithTools(infos)
	if err != nil {
		return nil, fmt.Errorf(`绑定 AI 工具失败：%w`, err)
	}
	return bound, nil
}

// streamChatParams 一次流式对话的输入（收敛为单结构体，过 param_count 门禁）：
// rc 为上游模型配置；messages / tools 为本轮对话内容与可声明工具；
// emit 接收流式事件（文本增量等），返回错误即中断对话。
type streamChatParams struct {
	rc       *ResolvedConfig
	messages []aidata.UpstreamMessage
	tools    []aidata.UpstreamTool
	emit     func(aidata.StreamEvent) error
}

// streamChat 通过 Eino 发起流式对话：文本增量转 delta 事件，
// 工具调用分片聚合后交给调用方执行。返回完整回答、工具调用与用量。
func (s *Service) streamChat(ctx context.Context, params streamChatParams) (string, []aidata.UpstreamToolCall, *aidata.Usage, error) {
	cm, err := newChatModel(ctx, params.rc, params.tools)
	if err != nil {
		return ``, nil, nil, err
	}
	in, err := toSchemaMessages(params.messages)
	if err != nil {
		return ``, nil, nil, err
	}
	stream, err := cm.Stream(ctx, in)
	if err != nil {
		return ``, nil, nil, err
	}
	if stream == nil {
		return ``, nil, nil, fmt.Errorf(`AI 服务返回空流`)
	}
	defer stream.Close()

	var answer strings.Builder
	var usage *aidata.Usage
	pending := map[int]*aidata.UpstreamToolCall{}
	maxIndex := -1
	for {
		chunk, recvErr := stream.Recv()
		if recvErr != nil {
			if errors.Is(recvErr, io.EOF) {
				break
			}
			return answer.String(), nil, usage, fmt.Errorf(`读取 AI 响应流失败：%w`, recvErr)
		}
		if chunk == nil {
			continue
		}
		if chunk.ResponseMeta != nil && chunk.ResponseMeta.Usage != nil {
			usage = &aidata.Usage{
				PromptTokens:     chunk.ResponseMeta.Usage.PromptTokens,
				CompletionTokens: chunk.ResponseMeta.Usage.CompletionTokens,
				TotalTokens:      chunk.ResponseMeta.Usage.TotalTokens,
			}
		}
		if strings.Compare(chunk.Content, ``) != 0 {
			if answer.Len() < maxBufferedAnswer {
				answer.WriteString(chunk.Content)
			}
			if err = params.emit(aidata.StreamEvent{Type: `delta`, Text: chunk.Content}); err != nil {
				return answer.String(), nil, usage, err
			}
		}
		for _, call := range chunk.ToolCalls {
			index := 0
			if call.Index != nil {
				index = *call.Index
			}
			entry := pending[index]
			if entry == nil {
				entry = &aidata.UpstreamToolCall{Type: `function`}
				pending[index] = entry
				if index > maxIndex {
					maxIndex = index
				}
			}
			if strings.Compare(call.ID, ``) != 0 {
				entry.ID = call.ID
			}
			if strings.Compare(call.Function.Name, ``) != 0 {
				entry.Function.Name = call.Function.Name
			}
			entry.Function.Arguments += call.Function.Arguments
		}
	}
	calls := make([]aidata.UpstreamToolCall, 0, len(pending))
	for i := 0; i <= maxIndex; i++ {
		if call := pending[i]; call != nil && strings.Compare(call.ID, ``) != 0 && strings.Compare(call.Function.Name, ``) != 0 {
			calls = append(calls, *call)
		}
	}
	return answer.String(), calls, usage, nil
}

// isBadRequest 判断上游是否以 400 拒绝请求（通常是不支持 tools 的中转端点）。
func isBadRequest(err error) bool {
	var apiErr *einoopenai.APIError
	return errors.As(err, &apiErr) && apiErr.HTTPStatusCode == 400
}

// toToolInfos 把面板声明的工具转换为 Eino 的 ToolInfo。
func toToolInfos(tools []aidata.UpstreamTool) ([]*schema.ToolInfo, error) {
	out := make([]*schema.ToolInfo, 0, len(tools))
	for _, item := range tools {
		params, err := json.Marshal(item.Function.Parameters)
		if err != nil {
			return nil, fmt.Errorf(`序列化工具 %s 参数失败：%w`, item.Function.Name, err)
		}
		js := &jsonschema.Schema{}
		if err = json.Unmarshal(params, js); err != nil {
			return nil, fmt.Errorf(`解析工具 %s 参数失败：%w`, item.Function.Name, err)
		}
		out = append(out, &schema.ToolInfo{
			Name:        item.Function.Name,
			Desc:        item.Function.Description,
			ParamsOneOf: schema.NewParamsOneOfByJSONSchema(js),
		})
	}
	return out, nil
}

// toSchemaMessages 把面板内部消息转换为 Eino 消息。
func toSchemaMessages(messages []aidata.UpstreamMessage) ([]*schema.Message, error) {
	out := make([]*schema.Message, 0, len(messages))
	for _, one := range messages {
		content, err := messageText(one.Content)
		if err != nil {
			return nil, err
		}
		switch one.Role {
		case `system`:
			out = append(out, schema.SystemMessage(content))
		case `assistant`:
			calls := make([]schema.ToolCall, 0, len(one.ToolCalls))
			for _, call := range one.ToolCalls {
				calls = append(calls, schema.ToolCall{
					ID:   call.ID,
					Type: call.Type,
					Function: schema.FunctionCall{
						Name:      call.Function.Name,
						Arguments: call.Function.Arguments,
					},
				})
			}
			out = append(out, schema.AssistantMessage(content, calls))
		case `tool`:
			out = append(out, schema.ToolMessage(content, one.ToolCallID))
		default:
			out = append(out, schema.UserMessage(content))
		}
	}
	return out, nil
}

// messageText 取消息文本；面板内部 content 既可能是字符串，也可能是 JSON 片段。
func messageText(content any) (string, error) {
	switch value := content.(type) {
	case nil:
		return ``, nil
	case string:
		return value, nil
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return ``, fmt.Errorf(`序列化对话消息失败：%w`, err)
		}
		return string(raw), nil
	}
}
