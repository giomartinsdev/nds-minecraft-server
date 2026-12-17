package craude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Message is one OpenAI-compatible chat message.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall is a function call requested by the model.
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

// FunctionCall carries the tool name and JSON arguments.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Tool is one function exposed to the model.
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction is the OpenAI tool schema.
type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ChatClient sends a chat completion request and returns the assistant message.
type ChatClient interface {
	Complete(ctx context.Context, messages []Message, tools []Tool) (Message, error)
}

// OpenAIClient talks to the 9router/OpenAI-compatible gateway.
type OpenAIClient struct {
	BaseURL   string
	Key       string
	Model     string
	MaxTokens int
	HTTP      *http.Client
}

// NewOpenAIClient builds the gateway client.
func NewOpenAIClient(baseURL, key, model string, maxTokens int, timeout time.Duration, httpClient *http.Client) *OpenAIClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	return &OpenAIClient{
		BaseURL:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Key:       strings.TrimSpace(key),
		Model:     strings.TrimSpace(model),
		MaxTokens: maxTokens,
		HTTP:      httpClient,
	}
}

type chatRequest struct {
	Model       string    `json:"model"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature"`
	Messages    []Message `json:"messages"`
	Tools       []Tool    `json:"tools,omitempty"`
	ToolChoice  string    `json:"tool_choice,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Complete sends one chat completion. The gateway sometimes answers HTTP 200
// with an `error` object; that is treated as a failure instead of an empty answer.
func (c *OpenAIClient) Complete(ctx context.Context, messages []Message, tools []Tool) (Message, error) {
	payload := chatRequest{
		Model:       c.Model,
		MaxTokens:   c.MaxTokens,
		Temperature: 0.1,
		Messages:    messages,
		Tools:       tools,
	}
	// Before the first tool result, force the model to consult a source instead
	// of answering from memory. Once a tool has run, leave it free to call more
	// tools or produce the final grounded answer.
	hasToolResult := false
	for _, message := range messages {
		if message.Role == "tool" {
			hasToolResult = true
			break
		}
	}
	if !hasToolResult && len(tools) > 0 {
		payload.ToolChoice = "required"
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Message{}, err
	}
	endpoint := c.BaseURL + "/v1/chat/completions"
	if _, err := url.ParseRequestURI(endpoint); err != nil {
		return Message{}, fmt.Errorf("AI URL inválida: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Message{}, fmt.Errorf("AI request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return Message{}, fmt.Errorf("AI read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return Message{}, fmt.Errorf("AI status %d", resp.StatusCode)
	}
	var decoded chatResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Message{}, fmt.Errorf("AI decode: %w", err)
	}
	if decoded.Error != nil && decoded.Error.Message != "" {
		return Message{}, errors.New(decoded.Error.Message)
	}
	if len(decoded.Choices) == 0 {
		return Message{}, errors.New("IA sem resposta")
	}
	return decoded.Choices[0].Message, nil
}

var _ ChatClient = (*OpenAIClient)(nil)
