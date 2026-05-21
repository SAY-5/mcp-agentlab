// Package chaos provides in-process fault injection used by the integration
// tests. It is *not* used at runtime by the production loop: every chaos
// hook is wired through an explicit interface in tests, never via global
// state. (We keep this package small on purpose; the broader benchmark
// suite lives in `tests/integration`.)
package chaos

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"

	"github.com/SAY-5/mcp-agentlab/internal/jsonrpc"
)

// FlakyCaller wraps a function and fails the first N invocations with a
// jsonrpc internal-error before passing the next call through. Used to
// exercise the retry classifier.
type FlakyCaller struct {
	failures   int32
	calls      int32
	underlying func(ctx context.Context, name string, args map[string]any) (json.RawMessage, *jsonrpc.Error, error)
}

// NewFlakyCaller wraps `fn` so that the first `failures` calls error out.
func NewFlakyCaller(failures int, fn func(ctx context.Context, name string, args map[string]any) (json.RawMessage, *jsonrpc.Error, error)) *FlakyCaller {
	return &FlakyCaller{failures: int32(failures), underlying: fn}
}

// Call delegates after the configured failure budget.
func (f *FlakyCaller) Call(ctx context.Context, name string, args map[string]any) (json.RawMessage, *jsonrpc.Error, error) {
	n := atomic.AddInt32(&f.calls, 1)
	if n <= atomic.LoadInt32(&f.failures) {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "chaos: synthetic transient"}, nil
	}
	if f.underlying == nil {
		return nil, nil, errors.New("chaos: no underlying caller")
	}
	return f.underlying(ctx, name, args)
}

// Calls returns the count of invocations.
func (f *FlakyCaller) Calls() int { return int(atomic.LoadInt32(&f.calls)) }
