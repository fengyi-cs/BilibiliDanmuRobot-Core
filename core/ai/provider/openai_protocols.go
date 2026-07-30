package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type protocolHTTPError struct {
	Protocol   string
	StatusCode int
	Message    string
}

func (e *protocolHTTPError) Error() string {
	return fmt.Sprintf("%s: upstream HTTP %d: %s", e.Protocol, e.StatusCode, e.Message)
}

type anthropicRequest struct {
	Model       string             `json:"model"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	MaxTokens   int                `json:"max_tokens"`
	Temperature *float64           `json:"temperature,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *openAIProvider) chatAnthropic(ctx context.Context, messages []Message, effective Config) (string, TokenUsage, error) {
	apiToken, apiURL, model := openAIConnection(effective)
	payload := anthropicRequest{Model: model, MaxTokens: 1024}
	var systems []string
	for _, message := range messages {
		role := strings.TrimSpace(message.Role)
		if strings.TrimSpace(message.Content) == "" {
			continue
		}
		if role == "system" {
			systems = append(systems, message.Content)
			continue
		}
		if role != "user" && role != "assistant" {
			return "", TokenUsage{}, fmt.Errorf("anthropic messages: unsupported message role %q", role)
		}
		payload.Messages = append(payload.Messages, anthropicMessage{Role: role, Content: message.Content})
	}
	if len(payload.Messages) == 0 {
		return "", TokenUsage{}, fmt.Errorf("anthropic messages: no input messages")
	}
	payload.System = strings.Join(systems, "\n\n")
	if value, ok := positiveInt(effective["max_tokens"]); ok {
		payload.MaxTokens = value
	}
	payload.Temperature = optionalFloat(effective["temperature"])

	var response anthropicResponse
	status, err := postProtocolJSON(ctx, strings.TrimRight(apiURL, "/")+"/messages", apiToken, "anthropic messages", payload, &response, map[string]string{
		"x-api-key":         apiToken,
		"anthropic-version": "2023-06-01",
	})
	if err != nil {
		return "", TokenUsage{}, err
	}
	if response.Error != nil {
		return "", TokenUsage{}, &protocolHTTPError{Protocol: "anthropic messages", StatusCode: status, Message: response.Error.Message}
	}
	usage := TokenUsage{
		PromptTokens:     response.Usage.InputTokens,
		CompletionTokens: response.Usage.OutputTokens,
		TotalTokens:      response.Usage.InputTokens + response.Usage.OutputTokens,
	}
	texts := make([]string, 0, len(response.Content))
	for _, content := range response.Content {
		if content.Type == "text" && strings.TrimSpace(content.Text) != "" {
			texts = append(texts, content.Text)
		}
	}
	if len(texts) == 0 {
		return "", usage, fmt.Errorf("anthropic messages: no text content returned")
	}
	return strings.Join(texts, "\n"), usage, nil
}

type geminiRequest struct {
	Contents          []geminiContent  `json:"contents"`
	SystemInstruction *geminiContent   `json:"systemInstruction,omitempty"`
	GenerationConfig  geminiGeneration `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGeneration struct {
	Temperature     *float64 `json:"temperature,omitempty"`
	MaxOutputTokens int      `json:"maxOutputTokens,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content geminiContent `json:"content"`
	} `json:"candidates"`
	Usage struct {
		PromptTokens     int `json:"promptTokenCount"`
		CompletionTokens int `json:"candidatesTokenCount"`
		TotalTokens      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *openAIProvider) chatGemini(ctx context.Context, messages []Message, effective Config) (string, TokenUsage, error) {
	apiToken, apiURL, model := openAIConnection(effective)
	payload := geminiRequest{}
	var systems []string
	for _, message := range messages {
		role := strings.TrimSpace(message.Role)
		if strings.TrimSpace(message.Content) == "" {
			continue
		}
		if role == "system" {
			systems = append(systems, message.Content)
			continue
		}
		if role != "user" && role != "assistant" {
			return "", TokenUsage{}, fmt.Errorf("gemini generateContent: unsupported message role %q", role)
		}
		if role == "assistant" {
			role = "model"
		}
		payload.Contents = append(payload.Contents, geminiContent{Role: role, Parts: []geminiPart{{Text: message.Content}}})
	}
	if len(payload.Contents) == 0 {
		return "", TokenUsage{}, fmt.Errorf("gemini generateContent: no input messages")
	}
	if system := strings.Join(systems, "\n\n"); system != "" {
		payload.SystemInstruction = &geminiContent{Role: "user", Parts: []geminiPart{{Text: system}}}
	}
	payload.GenerationConfig.Temperature = optionalFloat(effective["temperature"])
	if value, ok := positiveInt(effective["max_tokens"]); ok {
		payload.GenerationConfig.MaxOutputTokens = value
	}

	model = strings.TrimPrefix(model, "models/")
	endpoint := geminiBaseURL(apiURL) + "/models/" + url.PathEscape(model) + ":generateContent"
	var response geminiResponse
	status, err := postProtocolJSON(ctx, endpoint, apiToken, "gemini generateContent", payload, &response, map[string]string{
		"x-goog-api-key": apiToken,
	})
	if err != nil {
		return "", TokenUsage{}, err
	}
	if response.Error != nil {
		return "", TokenUsage{}, &protocolHTTPError{Protocol: "gemini generateContent", StatusCode: status, Message: response.Error.Message}
	}
	usage := TokenUsage{
		PromptTokens:     response.Usage.PromptTokens,
		CompletionTokens: response.Usage.CompletionTokens,
		TotalTokens:      response.Usage.TotalTokens,
	}
	var texts []string
	for _, candidate := range response.Candidates {
		for _, part := range candidate.Content.Parts {
			if strings.TrimSpace(part.Text) != "" {
				texts = append(texts, part.Text)
			}
		}
	}
	if len(texts) == 0 {
		return "", usage, fmt.Errorf("gemini generateContent: no text content returned")
	}
	return strings.Join(texts, "\n"), usage, nil
}

func postProtocolJSON(ctx context.Context, endpoint, apiToken, protocol string, requestPayload, responsePayload any, headers map[string]string) (int, error) {
	body, err := json.Marshal(requestPayload)
	if err != nil {
		return 0, fmt.Errorf("%s: encode request: %w", protocol, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("%s: build request: %w", protocol, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if apiToken != "" {
		req.Header.Set("Authorization", "Bearer "+apiToken)
	}
	for name, value := range headers {
		if value != "" {
			req.Header.Set(name, value)
		}
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", protocol, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("%s: read response: %w", protocol, err)
	}
	if err := json.Unmarshal(responseBody, responsePayload); err != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return resp.StatusCode, &protocolHTTPError{Protocol: protocol, StatusCode: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
		}
		return resp.StatusCode, fmt.Errorf("%s: upstream HTTP %d returned non-JSON", protocol, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := extractProtocolErrorMessage(responseBody)
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return resp.StatusCode, &protocolHTTPError{Protocol: protocol, StatusCode: resp.StatusCode, Message: message}
	}
	return resp.StatusCode, nil
}

func extractProtocolErrorMessage(body []byte) string {
	var payload struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return ""
	}
	if strings.TrimSpace(payload.Message) != "" {
		return payload.Message
	}
	var nested struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(payload.Error, &nested) == nil && strings.TrimSpace(nested.Message) != "" {
		return nested.Message
	}
	var plain string
	if json.Unmarshal(payload.Error, &plain) == nil {
		return strings.TrimSpace(plain)
	}
	return ""
}

func geminiBaseURL(apiURL string) string {
	base := strings.TrimRight(strings.TrimSpace(apiURL), "/")
	base = strings.TrimSuffix(base, "/v1beta")
	base = strings.TrimSuffix(base, "/v1")
	return base + "/v1beta"
}

func optionalFloat(raw string) *float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return nil
	}
	return &value
}

func positiveInt(raw string) (int, bool) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	return value, err == nil && value > 0
}
