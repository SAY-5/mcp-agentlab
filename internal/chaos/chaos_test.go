package chaos

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SAY-5/mcp-agentlab/internal/jsonrpc"
)

func TestFlakyCaller_FailsThenSucceeds(t *testing.T) {
	underlying := func(_ context.Context, _ string, _ map[string]any) (json.RawMessage, *jsonrpc.Error, error) {
		return json.RawMessage(`{"ok":true}`), nil, nil
	}
	f := NewFlakyCaller(2, underlying)

	// First two calls fail with transient.
	_, jerr, err := f.Call(context.Background(), "x", nil)
	if err != nil || jerr == nil || jerr.Code != jsonrpc.CodeInternalError {
		t.Fatalf("call 1: jerr=%v err=%v", jerr, err)
	}
	_, jerr, _ = f.Call(context.Background(), "x", nil)
	if jerr == nil {
		t.Fatal("call 2 should fail")
	}
	// Third call passes through.
	raw, jerr, err := f.Call(context.Background(), "x", nil)
	if err != nil || jerr != nil {
		t.Fatalf("call 3 should succeed: jerr=%v err=%v", jerr, err)
	}
	if string(raw) != `{"ok":true}` {
		t.Fatalf("raw = %s", raw)
	}
	if got := f.Calls(); got != 3 {
		t.Fatalf("calls = %d", got)
	}
}
