package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type openAIResponsesRequest struct {
	Model           string                 `json:"model"`
	Instructions    string                 `json:"instructions,omitempty"`
	Input           []openAIResponsesInput `json:"input"`
	Temperature     *float64               `json:"temperature,omitempty"`
	MaxOutputTokens int                    `json:"max_output_tokens,omitempty"`
}

type openAIResponsesInput struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponsesResponse struct {
	Status            string `json:"status"`
	OutputText        string `json:"output_text,omitempty"`
	IncompleteDetails *struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details,omitempty"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type,omitempty"`
		Code    any    `json:"code,omitempty"`
	} `json:"error,omitempty"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
	Output []struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"output"`
}

func (p *openAIProvider) chatResponses(ctx context.Context, messages []Message, effective Config) (string, TokenUsage, error) {
	apiToken, apiURL, model := openAIConnection(effective)
	reqPayload := openAIResponsesRequest{Model: model}

	var instructions []string
	for _, message := range messages {
		role := strings.TrimSpace(message.Role)
		content := strings.TrimSpace(message.Content)
		if content == "" {
			continue
		}
		if role == "system" {
			instructions = append(instructions, content)
			continue
		}
		if role != "user" && role != "assistant" {
			return "", TokenUsage{}, fmt.Errorf("openai responses: unsupported message role %q", role)
		}
		reqPayload.Input = append(reqPayload.Input, openAIResponsesInput{Role: role, Content: message.Content})
	}
	if len(reqPayload.Input) == 0 {
		return "", TokenUsage{}, fmt.Errorf("openai responses: no input messages")
	}
	reqPayload.Instructions = strings.Join(instructions, "\n\n")
	if raw := strings.TrimSpace(effective["temperature"]); raw != "" {
		if value, err := strconv.ParseFloat(raw, 64); err == nil {
			reqPayload.Temperature = &value
		}
	}
	if raw := strings.TrimSpace(effective["max_tokens"]); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value > 0 {
			reqPayload.MaxOutputTokens = value
		}
	}

	body, err := json.Marshal(reqPayload)
	if err != nil {
		return "", TokenUsage{}, fmt.Errorf("openai responses: encode request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(apiURL, "/")+"/responses", bytes.NewReader(body))
	if err != nil {
		return "", TokenUsage{}, fmt.Errorf("openai responses: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if apiToken != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiToken)
	}

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", TokenUsage{}, fmt.Errorf("openai responses: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", TokenUsage{}, fmt.Errorf("openai responses: read response: %w", err)
	}

	var payload openAIResponsesResponse
	if err := json.Unmarshal(responseBody, &payload); err != nil {
		return "", TokenUsage{}, fmt.Errorf("openai responses: upstream HTTP %d returned non-JSON", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || payload.Error != nil {
		message := http.StatusText(resp.StatusCode)
		if payload.Error != nil && strings.TrimSpace(payload.Error.Message) != "" {
			message = payload.Error.Message
		}
		return "", TokenUsage{}, &protocolHTTPError{Protocol: "openai responses", StatusCode: resp.StatusCode, Message: message}
	}

	usage := TokenUsage{
		PromptTokens:     payload.Usage.InputTokens,
		CompletionTokens: payload.Usage.OutputTokens,
		TotalTokens:      payload.Usage.TotalTokens,
	}
	texts := make([]string, 0, len(payload.Output))
	if text := strings.TrimSpace(payload.OutputText); text != "" {
		texts = append(texts, text)
	} else {
		for _, output := range payload.Output {
			for _, content := range output.Content {
				if content.Type == "output_text" && strings.TrimSpace(content.Text) != "" {
					texts = append(texts, content.Text)
				}
			}
		}
	}
	if len(texts) == 0 {
		if payload.IncompleteDetails != nil && payload.IncompleteDetails.Reason != "" {
			return "", usage, fmt.Errorf("openai responses: incomplete response: %s", payload.IncompleteDetails.Reason)
		}
		return "", usage, fmt.Errorf("openai responses: no output text returned (status %q)", payload.Status)
	}
	return strings.Join(texts, "\n"), usage, nil
}
