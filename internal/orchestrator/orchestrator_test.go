package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/provider"
	"github.com/SAY-5/mcp-agentlab/internal/tools"
	"github.com/SAY-5/mcp-agentlab/internal/trace"
)

// repoRoot walks up to find the directory containing go.mod.
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for d := wd; d != "/" && d != ""; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
	}
	t.Fatal("repo root not found")
	return ""
}

// scriptedProvider returns its calls in order.
type scriptedProvider struct {
	calls []provider.ToolCall
	i     int
}

func (s *scriptedProvider) Next(_ context.Context, _ []provider.Step) (provider.ToolCall, error) {
	if s.i >= len(s.calls) {
		return provider.ToolCall{}, provider.ErrPlanExhausted
	}
	c := s.calls[s.i]
	s.i++
	return c, nil
}

func (s *scriptedProvider) Name() string { return "scripted" }

func TestOrchestrator_FinishStopsTheLoop(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	root := repoRoot(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	r := tools.New()
	defer func() { _ = r.Close(context.Background()) }()
	env := []string{"PYTHONPATH=" + root}
	if err := r.Register(ctx, "finish", []string{"python3", "-m", "agentlab_tools.finish.server"}, env, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(ctx, "calculate", []string{"python3", "-m", "agentlab_tools.calculate.server"}, env, 5*time.Second); err != nil {
		t.Fatal(err)
	}

	prov := &scriptedProvider{calls: []provider.ToolCall{
		{Tool: "calculate", Arguments: map[string]any{"expression": "1+1"}},
		{Tool: "finish", Arguments: map[string]any{"answer": "ok"}},
		// Trailing call should never be invoked because finish terminates.
		{Tool: "calculate", Arguments: map[string]any{"expression": "2+2"}},
	}}
	exp := trace.NewInMemoryExporter()
	tr := trace.NewTracer(exp, "trace")
	orch := New(r, prov, tr, DefaultConfig())
	res, err := orch.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(res.Steps))
	}
	if res.FinalAnswer != "ok" {
		t.Fatalf("answer = %q", res.FinalAnswer)
	}
	if !res.Done {
		t.Fatal("expected done")
	}
}

func TestOrchestrator_PermanentErrorAborts(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	root := repoRoot(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	r := tools.New()
	defer func() { _ = r.Close(context.Background()) }()
	env := []string{"PYTHONPATH=" + root}
	if err := r.Register(ctx, "calculate", []string{"python3", "-m", "agentlab_tools.calculate.server"}, env, 5*time.Second); err != nil {
		t.Fatal(err)
	}

	prov := &scriptedProvider{calls: []provider.ToolCall{
		{Tool: "calculate", Arguments: map[string]any{"expression": "1/0"}}, // permanent
	}}
	exp := trace.NewInMemoryExporter()
	tr := trace.NewTracer(exp, "trace")
	orch := New(r, prov, tr, DefaultConfig())
	_, err := orch.Run(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	if !errorContains(err, "permanent") {
		t.Fatalf("expected permanent error, got %v", err)
	}

	// Trace must record exactly one attempt for the failing step.
	spans := exp.Spans()
	attempts := 0
	for _, s := range spans {
		if cls, ok := s.Attributes["attempt"]; ok {
			_ = cls
			attempts++
		}
	}
	if attempts != 1 {
		t.Fatalf("permanent error should not retry; got %d attempts", attempts)
	}
}

func TestOrchestrator_BudgetExhaustion(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	root := repoRoot(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	r := tools.New()
	defer func() { _ = r.Close(context.Background()) }()
	env := []string{"PYTHONPATH=" + root}
	if err := r.Register(ctx, "calculate", []string{"python3", "-m", "agentlab_tools.calculate.server"}, env, 5*time.Second); err != nil {
		t.Fatal(err)
	}

	// 5 successful calls but max_steps=3 → budget exhausted.
	calls := make([]provider.ToolCall, 5)
	for i := range calls {
		calls[i] = provider.ToolCall{Tool: "calculate", Arguments: map[string]any{"expression": "1+1"}}
	}
	prov := &scriptedProvider{calls: calls}
	exp := trace.NewInMemoryExporter()
	tr := trace.NewTracer(exp, "trace")
	cfg := DefaultConfig()
	cfg.MaxSteps = 3
	orch := New(r, prov, tr, cfg)
	_, err := orch.Run(ctx)
	if err == nil || !errorContains(err, "step budget") {
		t.Fatalf("expected budget exhausted, got %v", err)
	}
}

// errorContains is a lightweight substring check that tolerates wrapped errors.
func errorContains(err error, sub string) bool {
	if err == nil {
		return false
	}
	if s := err.Error(); contains(s, sub) {
		return true
	}
	var u interface{ Unwrap() error }
	if errors.As(err, &u) {
		return errorContains(u.Unwrap(), sub)
	}
	return false
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

var _ = json.Marshal // keep json import if needed in future expansions
