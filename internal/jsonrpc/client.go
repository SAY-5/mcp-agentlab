package jsonrpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// Client is a request/response JSON-RPC 2.0 client over newline-delimited
// JSON streams. It is safe for use from one goroutine at a time; the
// orchestrator serialises tool calls per session, so locking is sufficient.
type Client struct {
	w       io.Writer
	r       *bufio.Reader
	mu      sync.Mutex // serialises writes and protects nextID
	nextID  int64
	closed  atomic.Bool
	timeout time.Duration
}

// NewClient builds a client over the supplied streams. timeout=0 means none.
func NewClient(w io.Writer, r io.Reader, timeout time.Duration) *Client {
	return &Client{w: w, r: bufio.NewReader(r), timeout: timeout}
}

// Call sends a method+params and decodes the response. The result field is
// returned raw so callers (the orchestrator) can validate against a schema
// before unmarshalling.
func (c *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, *Error, error) {
	if c.closed.Load() {
		return nil, nil, errors.New("jsonrpc: client closed")
	}

	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()

	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, nil, fmt.Errorf("jsonrpc: marshal params: %w", err)
		}
		rawParams = b
	}

	req := Request{JSONRPC: "2.0", ID: id, Method: method, Params: rawParams}
	reqBytes, err := json.Marshal(req)
	if err != nil {
		return nil, nil, fmt.Errorf("jsonrpc: marshal request: %w", err)
	}

	c.mu.Lock()
	if _, err := c.w.Write(append(reqBytes, '\n')); err != nil {
		c.mu.Unlock()
		return nil, nil, fmt.Errorf("jsonrpc: write: %w", err)
	}
	// Read on the same lock to keep responses ordered per call. The tool
	// server is single-threaded, so one request <-> one response.
	respCh := make(chan readResult, 1)
	go func() {
		line, err := c.r.ReadBytes('\n')
		respCh <- readResult{line: line, err: err}
	}()

	deadline := ctx.Done()
	var timer <-chan time.Time
	if c.timeout > 0 {
		t := time.NewTimer(c.timeout)
		defer t.Stop()
		timer = t.C
	}

	select {
	case rr := <-respCh:
		c.mu.Unlock()
		if rr.err != nil && len(rr.line) == 0 {
			return nil, nil, fmt.Errorf("jsonrpc: read: %w", rr.err)
		}
		var resp Response
		if err := json.Unmarshal(rr.line, &resp); err != nil {
			return nil, nil, fmt.Errorf("jsonrpc: unmarshal response: %w: %q", err, string(rr.line))
		}
		if resp.ID != id {
			return nil, nil, fmt.Errorf("jsonrpc: id mismatch: want %d got %d", id, resp.ID)
		}
		return resp.Result, resp.Error, nil
	case <-deadline:
		c.mu.Unlock()
		return nil, nil, ctx.Err()
	case <-timer:
		c.mu.Unlock()
		return nil, nil, fmt.Errorf("jsonrpc: timeout after %s", c.timeout)
	}
}

// Close marks the client closed (the caller is responsible for tearing down
// the underlying streams).
func (c *Client) Close() { c.closed.Store(true) }

type readResult struct {
	line []byte
	err  error
}
