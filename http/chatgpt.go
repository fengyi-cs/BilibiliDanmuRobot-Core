package http

import (
	"bytes"
	"context"
	"fmt"

	"github.com/xbclub/BilibiliDanmuRobot-Core/svc"

	gogpt "github.com/sashabaranov/go-openai"
	"github.com/zeromicro/go-zero/core/logx"
)

func RequestChatgptRobot(msg string, svcCtx *svc.ServiceContext) (string, error) {
	// c := gogpt.NewClient(svcCtx.Config.ChatGPT.APIToken)
	cfg := gogpt.DefaultConfig(svcCtx.Config.ChatGPT.APIToken)
	apiURL := svcCtx.Config.ChatGPT.APIUrl
	if apiURL == "" {
		apiURL = "https://api.openai.com/v1"
	}
	cfg.BaseURL = apiURL
	c := gogpt.NewClientWithConfig(cfg)
	ctx := context.Background()
	msgs := ""
	prompt := svcCtx.Config.ChatGPT.Prompt
	if prompt == "" {
		prompt = "你是一个非常幽默的机器人助理，可以使用emoji表情符号，可以使用颜文字"
	}
	if svcCtx.Config.ChatGPT.Limit {
		prompt += fmt.Sprintf(" 尽可能的在%v个字内回答", svcCtx.Config.DanmuLen)
	}
	model := svcCtx.Config.ChatGPT.Model
	if model == "" {
		model = "gpt-4o-mini"
	}
	req := gogpt.ChatCompletionRequest{
		Model: model,
		Messages: []gogpt.ChatCompletionMessage{
			{
				Role: gogpt.ChatMessageRoleAssistant,
				//Content: fmt.Sprintf("你是一个非常幽默的机器人助理，尽可能的在%v个字符内回答，不要使用emoji等表情符号，可以使用颜文字", svcCtx.Config.DanmuLen),
				Content: prompt,
			},
			{
				Role:    gogpt.ChatMessageRoleUser,
				Content: msg,
			},
		},
	}
	resp, err := c.CreateChatCompletion(ctx, req)
	if err != nil {
		return "", err
	}
	logx.Infof("本次开销：%v tokens", resp.Usage.TotalTokens)
	for _, v := range resp.Choices {
		data := []byte(v.Message.Content)
		if bytes.HasPrefix(data, []byte{239, 188, 159}) {
			data = bytes.TrimPrefix(data, []byte{239, 188, 159})
		}
		data = bytes.ReplaceAll(data, []byte{10, 10}, []byte{})
		msgs += string(data)
	}
	return msgs, nil
}
