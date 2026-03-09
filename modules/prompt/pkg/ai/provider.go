package ai

import "context"

// Provider is the adapter interface for any AI/LLM backend.
// Implement this interface to plug in a different provider (e.g. Anthropic, Gemini, local model).
type Provider interface {
	// Process sends the given text along with a prompt instruction to the AI
	// and returns the generated result. Returns nil when the content does not match.
	Process(ctx context.Context, text, promptText string) (*string, error)
}
