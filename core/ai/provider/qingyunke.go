package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/go-resty/resty/v2"
)

func init() {
	Register("qingyunke", func(cfg Config) (Provider, error) {
		return &qingyunkeProvider{cfg: cfg}, nil
	})
}

type qingyunkeProvider struct {
	cfg Config
}

func (p *qingyunkeProvider) Name() string { return "qingyunke" }

func (p *qingyunkeProvider) Chat(ctx context.Context, messages []Message, cfg Config) (string, TokenUsage, error) {
	// Qingyunke is stateless — use the last user message
	msg := ""
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			msg = messages[i].Content
			break
		}
	}
	if msg == "" {
		return "", TokenUsage{}, fmt.Errorf("qingyunke: no user message found")
	}

	apiURL := p.cfg["api_url"]
	if apiURL == "" {
		apiURL = "http://api.qingyunke.com"
	}

	reqURL := apiURL + "/api.php?key=free&appid=0&msg=" + encodeQingyunkeMsg(msg) + "&_=" + fmt.Sprint(time.Now().UnixMicro())

	cli := resty.New()
	// honour context deadline
	if deadline, ok := ctx.Deadline(); ok {
		cli.SetTimeout(time.Until(deadline))
	}

	resp, err := cli.R().
		SetContext(ctx).
		SetHeader("Content-Type", "utf-8").
		Get(reqURL)
	if err != nil {
		return "", TokenUsage{}, fmt.Errorf("qingyunke request: %w", err)
	}

	var r struct {
		Result  int    `json:"result"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(resp.Body(), &r); err != nil {
		return "", TokenUsage{}, fmt.Errorf("qingyunke parse: %w", err)
	}

	// Qingyunke returns no token usage
	return r.Content, TokenUsage{}, nil
}

func encodeQingyunkeMsg(s string) string {
	var buffer bytes.Buffer
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			buffer.WriteRune(r)
		} else if r < utf8.RuneSelf {
			buffer.WriteString(url.QueryEscape(url.QueryEscape(string(r))))
		} else {
			buffer.WriteString(string(r))
		}
		i += size
	}
	return buffer.String()
}
