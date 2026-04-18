package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ChatGPTProvider implements Provider using the OpenAI Chat Completions API.
type ChatGPTProvider struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
}

type ChatGPTOption func(*ChatGPTProvider)

// WithModel overrides the default model.
func WithModel(model string) ChatGPTOption {
	return func(p *ChatGPTProvider) {
		p.model = model
	}
}

// WithBaseURL overrides the API base URL (useful for proxies or compatible APIs).
func WithBaseURL(url string) ChatGPTOption {
	return func(p *ChatGPTProvider) {
		p.baseURL = url
	}
}

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(c *http.Client) ChatGPTOption {
	return func(p *ChatGPTProvider) {
		p.httpClient = c
	}
}

// NewChatGPTProvider creates a ChatGPT-backed AI provider.
func NewChatGPTProvider(apiKey string, opts ...ChatGPTOption) *ChatGPTProvider {
	p := &ChatGPTProvider{
		apiKey:     apiKey,
		model:      "gpt-5-nano",
		baseURL:    "https://api.openai.com/v1",
		httpClient: http.DefaultClient,
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// --- OpenAI Chat Completions request / response types ---

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []chatChoice `json:"choices"`
	Error   *chatError   `json:"error,omitempty"`
}

type chatChoice struct {
	Message chatMessage `json:"message"`
}

type chatError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
}

// buildSystemPrompt wraps the user's prompt into a default instruction set that:
//  1. Checks whether the content satisfies the user's prompt; returns "NotMatch" if not.
//  2. When satisfied, produces the result as clean HTML suitable for an email body.
func buildSystemPrompt(userPrompt string) string {
	return `You are a content analyst. You will receive a block of text/HTML content and a user instruction.

Follow these rules strictly:

1. Evaluate whether the content is relevant to the user instruction below.
   - If the content does NOT satisfy the instruction, respond with exactly: NotMatch
   - Do NOT add any explanation or extra text when returning NotMatch.

2. If the content IS relevant, produce a result that fulfills the instruction.
   - Format your response as clean, well-structured HTML suitable for embedding directly inside an email <body>.
   - Use simple, email-safe HTML (no <script>, no <style> blocks, no external resources).
   - The output must look professional and be easy to read at a glance.
   - Use inline styles for readability. Guidelines:
       * Headings: <h2 style="font-size:16px;font-weight:600;color:#1a1a2e;margin:0 0 12px;">
       * Paragraphs: <p style="font-size:14px;color:#444444;line-height:1.7;margin:0 0 14px;">
       * Lists: <ul style="padding-left:0;list-style:none;margin:0 0 14px;"> with each item as
         <li style="font-size:14px;color:#444444;line-height:1.6;padding:8px 12px;margin-bottom:6px;background-color:#f8f9fb;border-radius:4px;border-left:3px solid #1a73e8;">
       * Links: <a href="..." style="color:#0092b8;text-decoration:none;"> — always use the full absolute URL (starting with https://); never use relative or internal paths.
       * Emphasis: <strong style="color:#1a1a2e;">
   - List items must be visually separated with padding and a left accent border so each item is easy to scan.
   - Use semantic tags: <h2>, <p>, <ul>/<ol>, <table>, <a href="...">, <strong>, <em>.
   - Do NOT wrap the output in <html>, <head>, or <body> tags — only the inner content.

User instruction: ` + userPrompt
}

// Process sends text and promptText to the OpenAI Chat Completions endpoint.
func (p *ChatGPTProvider) Process(ctx context.Context, text, promptText string) (*string, error) {
	systemPrompt := buildSystemPrompt(promptText)

	body := chatRequest{
		Model: p.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: text},
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var chatResp chatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if chatResp.Error != nil {
		return nil, fmt.Errorf("openai api error (%s): %s", chatResp.Error.Type, chatResp.Error.Message)
	}

	if len(chatResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices returned from openai")
	}

	content := chatResp.Choices[0].Message.Content
	if strings.TrimSpace(content) == "NotMatch" {
		return nil, nil
	}

	return &content, nil
}
