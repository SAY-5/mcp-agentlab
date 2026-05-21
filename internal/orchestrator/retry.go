package orchestrator

import (
	"context"
	"errors"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/jsonrpc"
	"github.com/SAY-5/mcp-agentlab/internal/tools"
)

// FailureClass tags a tool call failure for the retry policy.
type FailureClass string

const (
	// ClassTransient covers network/timeout/internal errors and is retried.
	ClassTransient FailureClass = "transient"
	// ClassPermanent covers schema validation, bad input, unknown tool. Not retried.
	ClassPermanent FailureClass = "permanent"
	// ClassOK means the step succeeded.
	ClassOK FailureClass = "ok"
)

// Classify decides which bucket an error falls into.
//
//   - context.DeadlineExceeded, context.Canceled: transient
//   - jsonrpc.Error with code -32603 (internal): transient
//   - jsonrpc.Error with codes -32001, -32002, -32600..-32602: permanent
//   - tools.SchemaValidationError: permanent
//   - everything else (transport errors, malformed responses): transient
func Classify(jerr *jsonrpc.Error, err error) FailureClass {
	if jerr == nil && err == nil {
		return ClassOK
	}
	if jerr != nil {
		switch jerr.Code {
		case jsonrpc.CodeInternalError:
			return ClassTransient
		case jsonrpc.CodeSchemaValidation,
			jsonrpc.CodePermanentTool,
			jsonrpc.CodeInvalidRequest,
			jsonrpc.CodeInvalidParams,
			jsonrpc.CodeMethodNotFound,
			jsonrpc.CodeParseError:
			return ClassPermanent
		default:
			return ClassPermanent
		}
	}
	var schemaErr *tools.SchemaValidationError
	if errors.As(err, &schemaErr) {
		return ClassPermanent
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return ClassTransient
	}
	// Default: transport hiccup, retry.
	return ClassTransient
}

// RetryConfig governs how many attempts a step gets and the backoff curve.
type RetryConfig struct {
	MaxAttempts int           `yaml:"max_attempts"`
	BaseDelay   time.Duration `yaml:"base_delay"`
	Multiplier  int           `yaml:"multiplier"`
}

// DefaultRetryConfig is the spec'd policy: 3 attempts at 100ms, 400ms, 1600ms.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{MaxAttempts: 3, BaseDelay: 100 * time.Millisecond, Multiplier: 4}
}

// BackoffFor returns the delay before attempt N (1-indexed); attempt 1 is 0.
func (c RetryConfig) BackoffFor(attempt int) time.Duration {
	if attempt <= 1 {
		return 0
	}
	d := c.BaseDelay
	for i := 2; i < attempt; i++ {
		d *= time.Duration(c.Multiplier)
	}
	return d
}
