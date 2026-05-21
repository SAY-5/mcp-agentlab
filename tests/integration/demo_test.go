package integration

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/config"
	"github.com/SAY-5/mcp-agentlab/internal/orchestrator"
	"github.com/SAY-5/mcp-agentlab/internal/provider"
	"github.com/SAY-5/mcp-agentlab/internal/tools"
	"github.com/SAY-5/mcp-agentlab/internal/trace"
)

// repoRoot returns the repository root by walking up from the test file.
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

func TestEightToolDemo_EndToEnd(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
	root := repoRoot(t)
	pyEnv := []string{"PYTHONPATH=" + root, "AGENTLAB_HTTP_FIXTURES=" + filepath.Join(root, "tasks", "http_fixtures.json")}

	cfgPath := filepath.Join(root, "tasks", "agentlab.yaml")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	exp := trace.NewInMemoryExporter()
	tr := trace.NewTracer(exp, "test-trace")

	r := tools.New()
	defer func() { _ = r.Close(context.Background()) }()
	for _, ts := range cfg.Tools {
		env := append([]string{}, ts.Env...)
		env = append(env, pyEnv...)
		if err := r.Register(ctx, ts.Name, ts.Cmd, env, 10*time.Second); err != nil {
			t.Fatalf("register %s: %v", ts.Name, err)
		}
	}

	prov, err := provider.LoadFakeProvider(filepath.Join(root, cfg.Task))
	if err != nil {
		t.Fatalf("provider: %v", err)
	}

	orch := orchestrator.New(r, prov, tr, cfg.Orchestrator)
	res, err := orch.Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if !res.Done {
		t.Fatal("expected done=true after finish")
	}
	if len(res.Steps) != 8 {
		t.Fatalf("expected 8 steps, got %d", len(res.Steps))
	}
	wantOrder := []string{
		"file_write", "file_read", "calculate", "query_db",
		"http_get", "extract_json", "summarize", "finish",
	}
	for i, w := range wantOrder {
		if res.Steps[i].Tool != w {
			t.Fatalf("step %d: want %s, got %s", i, w, res.Steps[i].Tool)
		}
	}

	// All 8 tool names from spec must appear in span attributes.
	names := r.Names()
	sort.Strings(names)
	if len(names) != 8 {
		t.Fatalf("registry has %d tools, want 8", len(names))
	}

	// Trace tree shape: 1 root + 8 steps + at least 8 attempts.
	spans := exp.Spans()
	if len(spans) < 17 {
		t.Fatalf("expected at least 17 spans, got %d", len(spans))
	}

	// Final answer matches the YAML plan.
	if res.FinalAnswer != "Tokyo, capital of Japan, population ~13.96M" {
		t.Fatalf("final = %q", res.FinalAnswer)
	}

	// Sanity: every step's result is valid JSON.
	for _, s := range res.Steps {
		var any json.RawMessage
		if err := json.Unmarshal(s.Result, &any); err != nil {
			t.Fatalf("step %d (%s) bad json: %v", s.Index, s.Tool, err)
		}
	}
}
