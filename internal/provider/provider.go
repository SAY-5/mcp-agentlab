// Package provider defines the agent's "brain": the policy that picks the
// next tool call given history. Two implementations are shipped:
//
//   - FakeProvider : reads a scripted plan from YAML. Deterministic; used in
//     every test and in the default `make demo`.
//   - ClaudeProvider : env-gated stub demonstrating where a live BYOK swap
//     would plug in. Never invoked in CI.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
)

// ToolCall is what a provider emits per step.
type ToolCall struct {
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
}

// Step is the record fed back into the provider so it can react. The
// FakeProvider ignores it (its plan is fixed); a real LLM provider would use
// it to update its context.
type Step struct {
	Index      int             `json:"index"`
	Tool       string          `json:"tool"`
	Arguments  map[string]any  `json:"arguments"`
	Result     json.RawMessage `json:"result,omitempty"`
	ErrorClass string          `json:"error_class,omitempty"`
	ErrorMsg   string          `json:"error_msg,omitempty"`
}

// Provider chooses the next tool call.
type Provider interface {
	// Next returns the next call. If err is non-nil the loop aborts.
	// Returning a `finish` ToolCall is the normal termination path.
	Next(ctx context.Context, history []Step) (ToolCall, error)
	// Name identifies the provider in traces.
	Name() string
}

// ErrPlanExhausted indicates the scripted provider has nothing left.
var ErrPlanExhausted = fmt.Errorf("provider: plan exhausted")
