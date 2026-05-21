package jsonrpc

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

// duplex pairs an in-memory writer with a reader so we can drive the client
// without a real subprocess.
type duplex struct {
	in  *bytes.Buffer
	out *bytes.Buffer
}

func newDuplex(replies ...string) *duplex {
	in := &bytes.Buffer{}
	in.WriteString(strings.Join(replies, "\n") + "\n")
	return &duplex{in: in, out: &bytes.Buffer{}}
}

func (d *duplex) Read(p []byte) (int, error)  { return d.in.Read(p) }
func (d *duplex) Write(p []byte) (int, error) { return d.out.Write(p) }

func TestCall_Success(t *testing.T) {
	d := newDuplex(`{"jsonrpc":"2.0","id":1,"result":{"value":42}}`)
	c := NewClient(d, d, time.Second)

	raw, jerr, err := c.Call(context.Background(), "tools/call", map[string]any{"name": "calc"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if jerr != nil {
		t.Fatalf("jerr: %v", jerr)
	}
	if got := string(raw); got != `{"value":42}` {
		t.Fatalf("raw = %q", got)
	}
	if !strings.Contains(d.out.String(), `"method":"tools/call"`) {
		t.Fatalf("wrote: %s", d.out.String())
	}
}

func TestCall_Error(t *testing.T) {
	d := newDuplex(`{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"bad params"}}`)
	c := NewClient(d, d, time.Second)

	_, jerr, err := c.Call(context.Background(), "tools/call", nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if jerr == nil {
		t.Fatalf("expected jerr")
	}
	if jerr.Code != CodeInvalidParams {
		t.Fatalf("code = %d", jerr.Code)
	}
	if jerr.IsTransient() {
		t.Fatalf("InvalidParams should not be transient")
	}
}

func TestCall_TransientClassification(t *testing.T) {
	internal := &Error{Code: CodeInternalError, Message: "oops"}
	if !internal.IsTransient() {
		t.Fatal("internal error should be transient")
	}
	custom := &Error{Code: CodePermanentTool, Message: "nope"}
	if custom.IsTransient() {
		t.Fatal("permanent tool should not be transient")
	}
}

func TestCall_IDMismatch(t *testing.T) {
	d := newDuplex(`{"jsonrpc":"2.0","id":99,"result":{}}`)
	c := NewClient(d, d, time.Second)
	_, _, err := c.Call(context.Background(), "x", nil)
	if err == nil || !strings.Contains(err.Error(), "id mismatch") {
		t.Fatalf("expected id mismatch, got %v", err)
	}
}
