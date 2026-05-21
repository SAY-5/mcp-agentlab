package jsonrpc

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// StdioServer wraps a child process whose stdin/stdout speak newline-JSON.
// It owns the lifecycle of the child.
type StdioServer struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	client *Client

	once sync.Once
}

// SpawnStdio launches a subprocess and wires up a JSON-RPC client.
// `args[0]` is the program. Optional env entries are appended.
func SpawnStdio(ctx context.Context, args []string, env []string, timeout time.Duration) (*StdioServer, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("jsonrpc: empty argv")
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("jsonrpc: stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("jsonrpc: stdout pipe: %w", err)
	}
	// stderr is intentionally inherited; tool servers can log freely.
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("jsonrpc: start: %w", err)
	}
	return &StdioServer{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		client: NewClient(stdin, stdout, timeout),
	}, nil
}

// Client returns the wrapped JSON-RPC client.
func (s *StdioServer) Client() *Client { return s.client }

// Close shuts the server down, attempting a clean shutdown method call first
// then killing the process if it does not exit promptly.
func (s *StdioServer) Close(ctx context.Context) error {
	var firstErr error
	s.once.Do(func() {
		ctxShut, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		_, _, _ = s.client.Call(ctxShut, "shutdown", map[string]any{})
		s.client.Close()
		_ = s.stdin.Close()

		done := make(chan error, 1)
		go func() { done <- s.cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				firstErr = err
			}
		case <-time.After(750 * time.Millisecond):
			_ = s.cmd.Process.Kill()
			firstErr = <-done
		}
		_ = s.stdout.Close()
	})
	return firstErr
}
