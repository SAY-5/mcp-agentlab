package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/jsonrpc"
	"github.com/SAY-5/mcp-agentlab/internal/tools"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name string
		jerr *jsonrpc.Error
		err  error
		want FailureClass
	}{
		{"ok", nil, nil, ClassOK},
		{"internal", &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "boom"}, nil, ClassTransient},
		{"schema", &jsonrpc.Error{Code: jsonrpc.CodeSchemaValidation, Message: "no"}, nil, ClassPermanent},
		{"permanent tool", &jsonrpc.Error{Code: jsonrpc.CodePermanentTool, Message: "no"}, nil, ClassPermanent},
		{"invalid params", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "no"}, nil, ClassPermanent},
		{"unknown code (treat as permanent)", &jsonrpc.Error{Code: -1, Message: "no"}, nil, ClassPermanent},
		{"schema go-side", nil, &tools.SchemaValidationError{Tool: "x", Errors: []string{"e"}}, ClassPermanent},
		{"ctx deadline", nil, context.DeadlineExceeded, ClassTransient},
		{"ctx canceled", nil, context.Canceled, ClassTransient},
		{"wrapped transport (default transient)", nil, errors.New("EOF"), ClassTransient},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.jerr, tc.err); got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestBackoffFor(t *testing.T) {
	c := DefaultRetryConfig()
	if c.BackoffFor(1) != 0 {
		t.Fatal("attempt 1 should be 0")
	}
	if got := c.BackoffFor(2); got != 100*time.Millisecond {
		t.Fatalf("attempt 2 = %s", got)
	}
	if got := c.BackoffFor(3); got != 400*time.Millisecond {
		t.Fatalf("attempt 3 = %s", got)
	}
	if got := c.BackoffFor(4); got != 1600*time.Millisecond {
		t.Fatalf("attempt 4 = %s", got)
	}
}
