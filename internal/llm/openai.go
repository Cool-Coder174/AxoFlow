package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const openaiEndpoint = "https://api.openai.com/v1/chat/completions"

// OpenAICompatibleProvider works with OpenAI and any OpenAI-compatible API (Grok/xAI, etc).
type OpenAICompatibleProvider struct {
	name        string
	displayName string
	endpoint    string
	apiKey      string
	defModel    string
	models      []string
	client      *http.Client
}

func NewOpenAIProvider(apiKey string) *OpenAICompatibleProvider {
	if apiKey == "" {
		apiKey = LookupAPIKey("OPENAI_API_KEY")
	}
	return &OpenAICompatibleProvider{
		name:        "openai",
		displayName: "OpenAI",
		endpoint:    openaiEndpoint,
		apiKey:      apiKey,
		defModel:    "gpt-4o",
		models:      []string{"gpt-4o", "gpt-4o-mini", "o3-mini"},
		client:      &http.Client{Timeout: 120 * time.Second},
	}
}

func NewGrokProvider(apiKey string) *OpenAICompatibleProvider {
	if apiKey == "" {
		apiKey = LookupAPIKey("GROK_API_KEY", "XAI_API_KEY")
	}
	return &OpenAICompatibleProvider{
		name:        "grok",
		displayName: "Grok / xAI",
		endpoint:    "https://api.x.ai/v1/chat/completions",
		apiKey:      apiKey,
		defModel:    "grok-3",
		models:      []string{"grok-3", "grok-3-mini"},
		client:      &http.Client{Timeout: 120 * time.Second},
	}
}

func (o *OpenAICompatibleProvider) Name() string        { return o.name }
func (o *OpenAICompatibleProvider) DisplayName() string  { return o.displayName }
func (o *OpenAICompatibleProvider) DefaultModel() string { return o.defModel }
func (o *OpenAICompatibleProvider) Available() bool      { return o.apiKey != "" }
func (o *OpenAICompatibleProvider) Models() []string     { return o.models }

type openaiRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream,omitempty"`
}

type openaiResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func (o *OpenAICompatibleProvider) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	model := req.Model
	if model == "" {
		model = o.defModel
	}

	msgs := req.Messages
	if req.System != "" {
		msgs = append([]Message{{Role: "system", Content: req.System}}, msgs...)
	}

	body, _ := json.Marshal(openaiRequest{Model: model, Messages: msgs})
	httpReq, err := http.NewRequestWithContext(ctx, "POST", o.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+o.apiKey)

	resp, err := o.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("%s: request failed: %w", o.name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("%s: status %d: %s", o.name, resp.StatusCode, string(b))
	}

	var result openaiResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("%s: decode: %w", o.name, err)
	}

	content := ""
	if len(result.Choices) > 0 {
		content = result.Choices[0].Message.Content
	}
	return &ChatResponse{
		Content: content, Model: model,
		Usage: Usage{PromptTokens: result.Usage.PromptTokens, CompletionTokens: result.Usage.CompletionTokens},
	}, nil
}

func (o *OpenAICompatibleProvider) Stream(ctx context.Context, req ChatRequest) (<-chan StreamChunk, error) {
	model := req.Model
	if model == "" {
		model = o.defModel
	}
	msgs := req.Messages
	if req.System != "" {
		msgs = append([]Message{{Role: "system", Content: req.System}}, msgs...)
	}

	body, _ := json.Marshal(openaiRequest{Model: model, Messages: msgs, Stream: true})
	httpReq, err := http.NewRequestWithContext(ctx, "POST", o.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+o.apiKey)

	resp, err := (&http.Client{Timeout: 0}).Do(httpReq)
	if err != nil {
		return nil, err
	}

	ch := make(chan StreamChunk, 32)
	go func() {
		defer close(ch)
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 64*1024), 64*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				ch <- StreamChunk{Done: true}
				return
			}
			var r openaiResponse
			if json.Unmarshal([]byte(data), &r) == nil && len(r.Choices) > 0 {
				delta := r.Choices[0].Delta.Content
				done := r.Choices[0].FinishReason == "stop"
				if delta != "" || done {
					ch <- StreamChunk{Content: delta, Done: done}
				}
				if done {
					return
				}
			}
		}
		ch <- StreamChunk{Done: true}
	}()
	return ch, nil
}
