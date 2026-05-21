// Package orchestrator runs the agent loop: ask provider for the next tool
// call, dispatch via the registry, validate the result, retry with
// backoff on transient failures, trace every step.
package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/jsonrpc"
	"github.com/SAY-5/mcp-agentlab/internal/provider"
	"github.com/SAY-5/mcp-agentlab/internal/tools"
	"github.com/SAY-5/mcp-agentlab/internal/trace"
)

// Config is the orchestrator's tuning surface.
type Config struct {
	MaxSteps    int           `yaml:"max_steps"`
	StepTimeout time.Duration `yaml:"step_timeout"`
	Retry       RetryConfig   `yaml:"retry"`
	FinishTool  string        `yaml:"finish_tool"` // default "finish"
}

// DefaultConfig is a sensible baseline.
func DefaultConfig() Config {
	return Config{
		MaxSteps:    16,
		StepTimeout: 5 * time.Second,
		Retry:       DefaultRetryConfig(),
		FinishTool:  "finish",
	}
}

// Result is what the loop returns.
type Result struct {
	Steps       []provider.Step `json:"steps"`
	FinalAnswer string          `json:"final_answer"`
	Done        bool            `json:"done"`
	RootSpan    string          `json:"root_span"`
}

// Orchestrator wires the pieces together.
type Orchestrator struct {
	registry *tools.Registry
	provider provider.Provider
	tracer   *trace.Tracer
	cfg      Config
}

// New builds an orchestrator. All pointers must be non-nil.
func New(registry *tools.Registry, prov provider.Provider, tracer *trace.Tracer, cfg Config) *Orchestrator {
	if cfg.FinishTool == "" {
		cfg.FinishTool = "finish"
	}
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = DefaultConfig().MaxSteps
	}
	if cfg.StepTimeout <= 0 {
		cfg.StepTimeout = DefaultConfig().StepTimeout
	}
	if cfg.Retry.MaxAttempts <= 0 {
		cfg.Retry = DefaultRetryConfig()
	}
	return &Orchestrator{registry: registry, provider: prov, tracer: tracer, cfg: cfg}
}

// Run executes the loop until the provider emits a `finish` tool call,
// the step budget is exhausted, or an unrecoverable error occurs.
func (o *Orchestrator) Run(ctx context.Context) (*Result, error) {
	rootSpan := o.tracer.Start("agent.run", "", map[string]any{
		"provider":   o.provider.Name(),
		"max_steps":  o.cfg.MaxSteps,
		"tool_count": len(o.registry.Names()),
	})
	defer rootSpan.End()

	res := &Result{RootSpan: rootSpan.SpanID()}

	for stepIdx := 0; stepIdx < o.cfg.MaxSteps; stepIdx++ {
		call, err := o.provider.Next(ctx, res.Steps)
		if err != nil {
			if errors.Is(err, provider.ErrPlanExhausted) {
				rootSpan.SetError(fmt.Errorf("plan exhausted after %d steps", stepIdx))
				return res, fmt.Errorf("orchestrator: plan exhausted before finish")
			}
			rootSpan.SetError(err)
			return res, fmt.Errorf("orchestrator: provider: %w", err)
		}

		step := provider.Step{Index: stepIdx, Tool: call.Tool, Arguments: call.Arguments}
		raw, jerr, callErr := o.runStep(ctx, stepIdx, call, rootSpan.SpanID())
		if callErr != nil {
			step.ErrorClass = string(ClassPermanent)
			if Classify(jerr, callErr) == ClassTransient {
				step.ErrorClass = string(ClassTransient)
			}
			step.ErrorMsg = callErr.Error()
			res.Steps = append(res.Steps, step)
			rootSpan.SetError(callErr)
			return res, callErr
		}
		if jerr != nil {
			step.ErrorClass = string(ClassPermanent)
			step.ErrorMsg = jerr.Message
			res.Steps = append(res.Steps, step)
			rootSpan.SetError(fmt.Errorf("tool %s returned jsonrpc error: %s", call.Tool, jerr.Message))
			return res, fmt.Errorf("orchestrator: tool %s permanent error: %s", call.Tool, jerr.Message)
		}

		step.Result = raw
		res.Steps = append(res.Steps, step)

		if call.Tool == o.cfg.FinishTool {
			var f struct {
				Answer string `json:"answer"`
				Done   bool   `json:"done"`
			}
			if err := json.Unmarshal(raw, &f); err == nil {
				res.FinalAnswer = f.Answer
				res.Done = f.Done
			}
			return res, nil
		}
	}

	rootSpan.SetError(fmt.Errorf("step budget exhausted"))
	return res, fmt.Errorf("orchestrator: step budget (%d) exhausted before finish", o.cfg.MaxSteps)
}

// runStep dispatches one tool call with retry+backoff and per-attempt tracing.
func (o *Orchestrator) runStep(ctx context.Context, stepIdx int, call provider.ToolCall, parentSpan string) (json.RawMessage, *jsonrpc.Error, error) {
	stepSpan := o.tracer.Start(fmt.Sprintf("agent.step[%d]", stepIdx), parentSpan, map[string]any{
		"tool_name": call.Tool,
		"step_idx":  stepIdx,
	})
	defer stepSpan.End()

	var lastErr error
	var lastJErr *jsonrpc.Error
	var lastRaw json.RawMessage

	for attempt := 1; attempt <= o.cfg.Retry.MaxAttempts; attempt++ {
		if d := o.cfg.Retry.BackoffFor(attempt); d > 0 {
			select {
			case <-time.After(d):
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		}

		attemptSpan := o.tracer.Start(
			fmt.Sprintf("agent.step[%d].attempt[%d]", stepIdx, attempt),
			stepSpan.SpanID(),
			map[string]any{
				"tool_name": call.Tool,
				"step_idx":  stepIdx,
				"attempt":   attempt,
			},
		)
		stepCtx, cancel := context.WithTimeout(ctx, o.cfg.StepTimeout)
		raw, jerr, err := o.registry.Call(stepCtx, call.Tool, call.Arguments)
		cancel()

		class := Classify(jerr, err)
		attemptSpan.SetAttr("class", string(class))
		attemptSpan.SetAttr("success", class == ClassOK)
		if jerr != nil {
			attemptSpan.SetAttr("jsonrpc_code", jerr.Code)
			attemptSpan.SetAttr("jsonrpc_message", truncate(jerr.Message, 256))
		}
		if err != nil {
			attemptSpan.SetError(err)
		}
		if class == ClassOK {
			attemptSpan.SetAttr("result_bytes", len(raw))
			if previewBytes := truncate(string(raw), 256); previewBytes != "" {
				attemptSpan.SetAttr("result_preview", previewBytes)
			}
			attemptSpan.End()
			stepSpan.SetAttr("attempts", attempt)
			stepSpan.SetAttr("success", true)
			return raw, nil, nil
		}
		attemptSpan.End()

		lastRaw = raw
		lastJErr = jerr
		lastErr = err

		if class == ClassPermanent {
			stepSpan.SetAttr("attempts", attempt)
			stepSpan.SetAttr("success", false)
			stepSpan.SetAttr("final_class", string(class))
			if err != nil {
				stepSpan.SetError(err)
			} else if jerr != nil {
				stepSpan.SetError(fmt.Errorf("%s", jerr.Message))
			}
			return lastRaw, lastJErr, lastErr
		}
		// transient: loop
	}

	stepSpan.SetAttr("attempts", o.cfg.Retry.MaxAttempts)
	stepSpan.SetAttr("success", false)
	stepSpan.SetAttr("final_class", string(ClassTransient))
	if lastErr != nil {
		stepSpan.SetError(lastErr)
	} else if lastJErr != nil {
		stepSpan.SetError(fmt.Errorf("%s", lastJErr.Message))
	}
	return lastRaw, lastJErr, lastErr
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
