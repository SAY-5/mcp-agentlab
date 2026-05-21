package provider

import (
	"context"
	"errors"
	"os"
)

// ClaudeProvider is an env-gated stub that documents the BYOK swap path.
// It is never invoked in CI; constructing it without a key returns an error
// so the production loop fails closed.
//
// To wire in a real Claude integration, replace Next() with the API call
// (anthropic-sdk-go would be the natural pick) and map its tool-use blocks
// into ToolCall values.
type ClaudeProvider struct {
	apiKey string
	model  string
}

// NewClaudeProvider reads ANTHROPIC_API_KEY and ANTHROPIC_MODEL from env.
// Returns ErrClaudeNotConfigured if the key is missing.
func NewClaudeProvider() (*ClaudeProvider, error) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		return nil, ErrClaudeNotConfigured
	}
	model := os.Getenv("ANTHROPIC_MODEL")
	if model == "" {
		model = "claude-3-5-sonnet-latest"
	}
	return &ClaudeProvider{apiKey: key, model: model}, nil
}

// ErrClaudeNotConfigured is returned when env is not set.
var ErrClaudeNotConfigured = errors.New("provider: ANTHROPIC_API_KEY not set (this is the BYOK swap path)")

// Next is unimplemented on purpose; this stub exists to document the seam.
func (c *ClaudeProvider) Next(_ context.Context, _ []Step) (ToolCall, error) {
	return ToolCall{}, errors.New("provider: ClaudeProvider.Next is not implemented in this repo (BYOK seam only); use FakeProvider")
}

// Name returns "claude:<model>".
func (c *ClaudeProvider) Name() string { return "claude:" + c.model }
