package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// pythonAvailable returns the python3 path if it can be invoked.
func pythonAvailable(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available")
	}
	return p
}

// repoRoot returns the absolute path to the repo root.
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

func TestRegistry_Calculate(t *testing.T) {
	py := pythonAvailable(t)
	root := repoRoot(t)
	pyEnv := []string{"PYTHONPATH=" + root}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	r := New()
	defer func() { _ = r.Close(context.Background()) }()

	if err := r.Register(ctx, "calculate", []string{py, "-m", "agentlab_tools.calculate.server"}, pyEnv, 5*time.Second); err != nil {
		t.Fatalf("register: %v", err)
	}
	if got := r.Names(); len(got) != 1 || got[0] != "calculate" {
		t.Fatalf("names: %v", got)
	}
	if _, ok := r.Descriptor("calculate"); !ok {
		t.Fatal("descriptor missing")
	}

	raw, jerr, err := r.Call(ctx, "calculate", map[string]any{"expression": "2+3*4"})
	if err != nil {
		t.Fatalf("call err: %v", err)
	}
	if jerr != nil {
		t.Fatalf("call jerr: %v", jerr)
	}
	var out struct {
		Value float64 `json:"value"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Value != 14 {
		t.Fatalf("value = %v", out.Value)
	}
}

func TestRegistry_SchemaValidationFailure(t *testing.T) {
	py := pythonAvailable(t)
	root := repoRoot(t)
	pyEnv := []string{"PYTHONPATH=" + root}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	r := New()
	defer func() { _ = r.Close(context.Background()) }()

	if err := r.Register(ctx, "calculate", []string{py, "-m", "agentlab_tools.calculate.server"}, pyEnv, 5*time.Second); err != nil {
		t.Fatalf("register: %v", err)
	}

	// Missing required field.
	_, _, err := r.Call(ctx, "calculate", map[string]any{"bogus": "x"})
	if err == nil {
		t.Fatal("expected schema validation error")
	}
	var sve *SchemaValidationError
	if !errors.As(err, &sve) {
		t.Fatalf("expected SchemaValidationError, got %T", err)
	}
}

func TestRegistry_PermanentToolError(t *testing.T) {
	py := pythonAvailable(t)
	root := repoRoot(t)
	pyEnv := []string{"PYTHONPATH=" + root}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	r := New()
	defer func() { _ = r.Close(context.Background()) }()

	if err := r.Register(ctx, "calculate", []string{py, "-m", "agentlab_tools.calculate.server"}, pyEnv, 5*time.Second); err != nil {
		t.Fatalf("register: %v", err)
	}

	_, jerr, err := r.Call(ctx, "calculate", map[string]any{"expression": "1/0"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if jerr == nil {
		t.Fatal("expected jsonrpc error for div by zero")
	}
	// PermanentTool or InternalError accepted; spec says permanent.
	if jerr.Code != -32002 {
		t.Fatalf("code = %d (want -32002 permanent)", jerr.Code)
	}
}
